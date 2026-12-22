//! The endpoint: MCP's Streamable HTTP transport, answered with plain JSON.
//!
//! The spec lets a server answer every POST with one JSON body rather than an
//! event stream, and nothing here needs to push messages unasked, so a GET
//! (the stream for server-sent messages) is refused with 405, which the spec
//! allows. Sessions exist only to remember which agent is which.

use std::time::Duration;

use axum::body::Bytes;
use axum::extract::State;
use axum::http::{header, HeaderMap, Method, StatusCode};
use axum::response::{IntoResponse, Response};
use axum::routing::any;
use axum::Router;
use serde_json::{json, Value};
use tauri::{AppHandle, Manager};

use super::{tools, Client, ENDPOINT_PATH};
use crate::state::AppState;

/// Protocol revisions this server speaks, newest first.
const PROTOCOL_VERSIONS: &[&str] = &["2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"];

const INSTRUCTIONS: &str = "Gearswap Lab builds GearSwap files for Final Fantasy XI (Windower) out of blocks. \
A project is one generated Lua file for one job. It has a flow (registrations: the moments the player \
dresses for, such as idle, engaged or midcast on Cure, each with the gear to wear), named gear sets, and \
modes (toggles the player cycles in game). The Lua is generated for the project's framework: the SnugSwap library, or Mote's include (Mote-Include.lua) that comes with GearSwap; the flow means the same either way.\n\n\
Read before you write: get_project shows everything, get_lua shows the file it produces, and \
get_flow_reference explains the flow's JSON before you edit one. Prefer set_gear_set for gear changes; \
update_project replaces whole parts (the flow, the modes) and needs the version you read. \
Every change is saved as a new version with your note, and the user can restore any earlier version, \
so say what you changed in the note. The user may be looking at the project in the app while you work.";

pub struct Running {
    pub port: u16,
    shutdown: Option<tokio::sync::oneshot::Sender<()>>,
    task: tauri::async_runtime::JoinHandle<()>,
}

impl Running {
    pub async fn stop(mut self) {
        if let Some(tx) = self.shutdown.take() {
            let _ = tx.send(());
        }
        // A client holding a connection open shouldn't keep the old port.
        if tokio::time::timeout(Duration::from_secs(3), &mut self.task).await.is_err() {
            self.task.abort();
        }
    }
}

pub async fn start(app: AppHandle, port: u16) -> Result<Running, String> {
    let listener = tokio::net::TcpListener::bind(("127.0.0.1", port)).await.map_err(|e| {
        if e.kind() == std::io::ErrorKind::AddrInUse {
            format!("Port {port} is already in use by another program. Choose another port.")
        } else {
            format!("Couldn't listen on port {port}: {e}")
        }
    })?;
    let router = Router::new().route(ENDPOINT_PATH, any(endpoint)).fallback(not_found).with_state(app);
    let (tx, rx) = tokio::sync::oneshot::channel::<()>();
    let task = tauri::async_runtime::spawn(async move {
        let served = axum::serve(listener, router).with_graceful_shutdown(async {
            let _ = rx.await;
        });
        if let Err(e) = served.await {
            log::warn!("mcp: server stopped: {e}");
        }
    });
    Ok(Running { port, shutdown: Some(tx), task })
}

async fn not_found() -> Response {
    (StatusCode::NOT_FOUND, format!("Gearswap Lab's MCP endpoint is {ENDPOINT_PATH}")).into_response()
}

async fn endpoint(State(app): State<AppHandle>, method: Method, headers: HeaderMap, body: Bytes) -> Response {
    if let Err(refused) = guard(&app, &headers) {
        return refused;
    }
    match method {
        Method::POST => post(&app, &headers, &body).await,
        Method::DELETE => {
            if let Some(id) = session_id(&headers) {
                app.state::<AppState>().mcp.sessions.lock().unwrap_or_else(|e| e.into_inner()).remove(id);
            }
            StatusCode::NO_CONTENT.into_response()
        }
        _ => (StatusCode::METHOD_NOT_ALLOWED, [(header::ALLOW, "POST, DELETE")]).into_response(),
    }
}

// ---------------------------------------------------------------- who may ask

fn forbidden(message: &str) -> Response {
    (StatusCode::FORBIDDEN, [(header::CONTENT_TYPE, "application/json")], json!({ "error": message }).to_string())
        .into_response()
}

fn is_loopback_host(host: &str) -> bool {
    // "127.0.0.1:7531", "localhost", "[::1]:7531"
    let name = match host.rsplit_once(':') {
        Some((name, port)) if !name.is_empty() && port.chars().all(|c| c.is_ascii_digit()) && !host.ends_with(']') => name,
        _ => host,
    };
    matches!(name.to_ascii_lowercase().as_str(), "127.0.0.1" | "localhost" | "[::1]")
}

/// Loopback only, by name as well as by socket: a web page that rebinds its
/// own domain to 127.0.0.1 still sends its own Host and Origin, and is turned
/// away here before the token is even looked at.
fn guard(app: &AppHandle, headers: &HeaderMap) -> Result<(), Response> {
    let host = headers.get(header::HOST).and_then(|h| h.to_str().ok()).unwrap_or("");
    if !is_loopback_host(host) {
        return Err(forbidden("Gearswap Lab only answers requests addressed to 127.0.0.1 or localhost."));
    }
    if let Some(origin) = headers.get(header::ORIGIN) {
        let origin = origin.to_str().unwrap_or("");
        let host = origin.strip_prefix("http://").or_else(|| origin.strip_prefix("https://"));
        if !host.is_some_and(is_loopback_host) {
            return Err(forbidden("Gearswap Lab doesn't answer requests from web pages."));
        }
    }

    let state = app.state::<AppState>();
    let expected = state.mcp.token().unwrap_or_default();
    let given = headers
        .get(header::AUTHORIZATION)
        .and_then(|h| h.to_str().ok())
        .and_then(|h| h.strip_prefix("Bearer ").or_else(|| h.strip_prefix("bearer ")))
        .map(str::trim)
        .unwrap_or("");
    if expected.is_empty() || !same(given.as_bytes(), expected.as_bytes()) {
        // 403 rather than 401: a 401 sends some clients off looking for an
        // OAuth server that isn't there, which hides the real problem.
        return Err(forbidden(
            "Missing or wrong access token. Copy it from Gearswap Lab: Settings → Agents.",
        ));
    }
    Ok(())
}

/// Compares in time that depends only on the length.
fn same(a: &[u8], b: &[u8]) -> bool {
    a.len() == b.len() && a.iter().zip(b).fold(0u8, |acc, (x, y)| acc | (x ^ y)) == 0
}

fn session_id(headers: &HeaderMap) -> Option<&str> {
    headers.get("mcp-session-id").and_then(|h| h.to_str().ok()).filter(|s| !s.is_empty())
}

// ---------------------------------------------------------------- JSON-RPC

fn json_response(body: Value) -> Response {
    (StatusCode::OK, [(header::CONTENT_TYPE, "application/json")], body.to_string()).into_response()
}

fn rpc_result(id: Value, result: Value) -> Value {
    json!({ "jsonrpc": "2.0", "id": id, "result": result })
}

fn rpc_error(id: Value, code: i64, message: impl Into<String>) -> Value {
    json!({ "jsonrpc": "2.0", "id": id, "error": { "code": code, "message": message.into() } })
}

async fn post(app: &AppHandle, headers: &HeaderMap, body: &[u8]) -> Response {
    let message: Value = match serde_json::from_slice(body) {
        Ok(v) => v,
        Err(_) => return (StatusCode::BAD_REQUEST, json_response(rpc_error(Value::Null, -32700, "Parse error"))).into_response(),
    };
    if message.is_array() {
        return json_response(rpc_error(Value::Null, -32600, "Send one message at a time: batches aren't supported."));
    }
    let method = message.get("method").and_then(Value::as_str);
    let id = message.get("id").cloned().filter(|v| !v.is_null());
    let (Some(method), Some(id)) = (method, id) else {
        // A notification, or an answer to a question this server never asks.
        return StatusCode::ACCEPTED.into_response();
    };
    let params = message.get("params").cloned().unwrap_or(Value::Null);
    let state = app.state::<AppState>();

    match method {
        "initialize" => {
            let asked = params.get("protocolVersion").and_then(Value::as_str).unwrap_or("");
            let version = PROTOCOL_VERSIONS.iter().find(|v| **v == asked).unwrap_or(&PROTOCOL_VERSIONS[0]);
            let info = params.get("clientInfo");
            let name = info
                .and_then(|i| i.get("title").or_else(|| i.get("name")))
                .and_then(Value::as_str)
                .map(str::trim)
                .filter(|n| !n.is_empty())
                .unwrap_or("An agent")
                .chars()
                .take(60)
                .collect::<String>();
            let session = uuid::Uuid::new_v4().to_string();
            state.mcp.sessions.lock().unwrap_or_else(|e| e.into_inner()).insert(session.clone(), Client { name: name.clone() });
            log::info!("mcp: {name} connected");
            super::emit_overview(app);

            let result = json!({
                "protocolVersion": version,
                "capabilities": { "tools": { "listChanged": false } },
                "serverInfo": { "name": "gearswaplab", "title": "Gearswap Lab", "version": state.version },
                "instructions": INSTRUCTIONS,
            });
            let mut response = json_response(rpc_result(id, result));
            if let Ok(v) = session.parse() {
                response.headers_mut().insert("mcp-session-id", v);
            }
            response
        }
        "ping" => json_response(rpc_result(id, json!({}))),
        "tools/list" => json_response(rpc_result(id, json!({ "tools": tools::list() }))),
        "tools/call" => {
            let client = state.mcp.client(session_id(headers));
            match tools::call(app, &client, params).await {
                Ok(result) => json_response(rpc_result(id, result)),
                Err((code, message)) => json_response(rpc_error(id, code, message)),
            }
        }
        "resources/list" => json_response(rpc_result(id, json!({ "resources": [] }))),
        "prompts/list" => json_response(rpc_result(id, json!({ "prompts": [] }))),
        _ => json_response(rpc_error(id, -32601, format!("Gearswap Lab doesn't do {method}."))),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn loopback_hosts_only() {
        for ok in ["127.0.0.1:7531", "localhost:7531", "LOCALHOST", "[::1]:7531", "[::1]", "127.0.0.1"] {
            assert!(is_loopback_host(ok), "{ok}");
        }
        for bad in ["evil.example:7531", "127.0.0.1.evil.example", "", "192.168.1.4:7531", "localhost.evil:80"] {
            assert!(!is_loopback_host(bad), "{bad}");
        }
    }

    #[test]
    fn compares_whole_tokens() {
        assert!(same(b"gsl_abc", b"gsl_abc"));
        assert!(!same(b"gsl_abc", b"gsl_abd"));
        assert!(!same(b"gsl_ab", b"gsl_abc"));
        assert!(!same(b"", b"gsl_abc"));
    }
}
