//! `gearswaplab mcp`: the server, over stdin and stdout.
//!
//! Some MCP clients (Claude Desktop among them) start local servers as a
//! command and talk to them over stdio rather than HTTP. This relays each line
//! the client writes to the running app's endpoint and writes the answer back.
//! It finds the endpoint and the token in the app's own database, so the
//! client's configuration needs nothing but this program's path, and keeps
//! working when the user changes the port or makes a new token.
//!
//! It never opens a window and never starts the app: the app has to be
//! running with Agents turned on, and if it isn't, every request is answered
//! with an error that says so.

use std::path::PathBuf;
use std::sync::Arc;

use rusqlite::{Connection, OpenFlags};
use serde_json::{json, Value};
use tokio::io::{AsyncBufReadExt, AsyncWriteExt, BufReader};
use tokio::sync::Mutex;

use crate::settings::DEFAULT_MCP_PORT;

/// The bundle identifier from tauri.conf.json: the data folder's name.
const IDENTIFIER: &str = "dev.gearswaplab.desktop";

#[derive(Clone)]
struct Endpoint {
    url: String,
    token: String,
}

/// Where the app keeps its database: `GSL_DATA_DIR`, else the folder Tauri's
/// `app_data_dir` names on this platform.
fn data_dir() -> Option<PathBuf> {
    if let Some(dir) = std::env::var_os("GSL_DATA_DIR").filter(|v| !v.is_empty()) {
        return Some(PathBuf::from(dir));
    }
    let env = |k: &str| std::env::var_os(k).filter(|v| !v.is_empty()).map(PathBuf::from);
    let base = if cfg!(windows) {
        env("APPDATA")
    } else if cfg!(target_os = "macos") {
        env("HOME").map(|h| h.join("Library/Application Support"))
    } else {
        env("XDG_DATA_HOME").or_else(|| env("HOME").map(|h| h.join(".local/share")))
    };
    base.map(|b| b.join(IDENTIFIER))
}

/// The endpoint, from the environment (`GSL_MCP_URL`, `GSL_MCP_TOKEN`) or the
/// app's settings.
fn endpoint() -> Result<Endpoint, String> {
    let env = |k: &str| std::env::var(k).ok().filter(|v| !v.trim().is_empty());
    if let (Some(url), Some(token)) = (env("GSL_MCP_URL"), env("GSL_MCP_TOKEN")) {
        return Ok(Endpoint { url, token });
    }
    let db = data_dir().ok_or("Couldn't work out where Gearswap Lab keeps its data.")?.join("gearswaplab.db");
    if !db.exists() {
        return Err(format!("Gearswap Lab hasn't been run on this computer yet (no {}).", db.display()));
    }
    let conn = Connection::open_with_flags(&db, OpenFlags::SQLITE_OPEN_READ_WRITE | OpenFlags::SQLITE_OPEN_NO_MUTEX)
        .map_err(|e| format!("Couldn't read Gearswap Lab's settings: {e}"))?;
    let _ = conn.busy_timeout(std::time::Duration::from_secs(3));
    let get = |k: &str| -> Option<String> {
        conn.query_row("SELECT value FROM settings WHERE key = ?1", [k], |r| r.get(0)).ok()
    };
    let port = get("mcp_port").and_then(|p| p.parse::<u16>().ok()).unwrap_or(DEFAULT_MCP_PORT);
    let token = get("mcp_token")
        .ok_or("Agents haven't been turned on in Gearswap Lab yet: Settings → Agents.")?;
    Ok(Endpoint { url: env("GSL_MCP_URL").unwrap_or_else(|| format!("http://127.0.0.1:{port}{}", super::ENDPOINT_PATH)), token })
}

pub fn run() -> i32 {
    let runtime = match tokio::runtime::Builder::new_current_thread().enable_all().build() {
        Ok(r) => r,
        Err(e) => {
            eprintln!("gearswaplab mcp: {e}");
            return 1;
        }
    };
    runtime.block_on(relay())
}

struct Shared {
    client: reqwest::Client,
    endpoint: Mutex<Option<Endpoint>>,
    session: Mutex<Option<String>>,
    out: Mutex<tokio::io::Stdout>,
}

async fn relay() -> i32 {
    let shared = Arc::new(Shared {
        client: reqwest::Client::builder()
            .no_proxy()
            .connect_timeout(std::time::Duration::from_secs(5))
            .build()
            .expect("an HTTP client"),
        endpoint: Mutex::new(None),
        session: Mutex::new(None),
        out: Mutex::new(tokio::io::stdout()),
    });
    let mut lines = BufReader::new(tokio::io::stdin()).lines();
    let mut tasks = tokio::task::JoinSet::new();
    loop {
        match lines.next_line().await {
            Ok(Some(line)) if line.trim().is_empty() => continue,
            // The handshake first and alone: it opens the session that every
            // later message carries, and says which agent this is.
            Ok(Some(line)) if line.contains("\"initialize\"") => forward(&shared, line).await,
            Ok(Some(line)) => {
                let shared = shared.clone();
                tasks.spawn(async move { forward(&shared, line).await });
            }
            // The client closed stdin: finish what is in flight, then go.
            Ok(None) | Err(_) => break,
        }
    }
    while tasks.join_next().await.is_some() {}
    0
}

async fn write_line(shared: &Shared, message: &Value) {
    let mut out = shared.out.lock().await;
    let _ = out.write_all(format!("{message}\n").as_bytes()).await;
    let _ = out.flush().await;
}

async fn forward(shared: &Shared, line: String) {
    let id = serde_json::from_str::<Value>(&line).ok().and_then(|m| m.get("id").cloned()).filter(|v| !v.is_null());
    match post(shared, &line, true).await {
        Ok(Some(reply)) => write_line(shared, &reply).await,
        Ok(None) => {}
        Err(message) => {
            eprintln!("gearswaplab mcp: {message}");
            if let Some(id) = id {
                let reply = json!({ "jsonrpc": "2.0", "id": id, "error": { "code": -32000, "message": message } });
                write_line(shared, &reply).await;
            }
        }
    }
}

/// Sends one message; `Ok(None)` for one that has no answer.
async fn post(shared: &Shared, line: &str, retry: bool) -> Result<Option<Value>, String> {
    let ep = {
        let mut cached = shared.endpoint.lock().await;
        if cached.is_none() {
            *cached = Some(endpoint()?);
        }
        cached.clone().expect("just set")
    };
    let mut request = shared
        .client
        .post(&ep.url)
        .header("content-type", "application/json")
        .header("accept", "application/json, text/event-stream")
        .bearer_auth(&ep.token)
        .body(line.to_string());
    if let Some(session) = shared.session.lock().await.clone() {
        request = request.header("mcp-session-id", session);
    }
    let response = request.send().await.map_err(|_| {
        format!("Gearswap Lab isn't answering at {}. Open the app and turn on Settings → Agents.", ep.url)
    })?;
    let status = response.status();
    if status == reqwest::StatusCode::FORBIDDEN && retry {
        // The token or port may have changed since this relay started.
        *shared.endpoint.lock().await = None;
        return Box::pin(post(shared, line, false)).await;
    }
    if let Some(session) = response.headers().get("mcp-session-id").and_then(|v| v.to_str().ok()) {
        *shared.session.lock().await = Some(session.to_string());
    }
    if status == reqwest::StatusCode::ACCEPTED {
        return Ok(None);
    }
    let text = response.text().await.map_err(|e| format!("Gearswap Lab's answer was cut off: {e}"))?;
    if !status.is_success() {
        let reason = serde_json::from_str::<Value>(&text)
            .ok()
            .and_then(|v| v.get("error").and_then(Value::as_str).map(str::to_string))
            .unwrap_or(text);
        return Err(format!("Gearswap Lab refused the request ({status}): {reason}"));
    }
    serde_json::from_str::<Value>(&text).map(Some).map_err(|e| format!("Gearswap Lab sent something that isn't JSON: {e}"))
}

#[cfg(test)]
mod tests {
    #[test]
    fn identifier_matches_the_bundle() {
        let conf: serde_json::Value = serde_json::from_str(include_str!("../../tauri.conf.json")).unwrap();
        assert_eq!(conf["identifier"], super::IDENTIFIER);
    }
}
