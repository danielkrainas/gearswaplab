//! Bring your own agent: an MCP server inside the app.
//!
//! When the user turns it on in Settings, the app listens on a loopback port
//! for the Model Context Protocol (Streamable HTTP, JSON responses), so an
//! agent they already use — Claude Desktop, Claude Code, anything that speaks
//! MCP — can read their projects, explain them, and, if they allow it, change
//! them. Apps that only launch local commands reach the same server through
//! `gearswaplab mcp`, a stdio relay in this same binary (`stdio.rs`).
//!
//! Nothing here trusts the network: the server binds to 127.0.0.1 only, checks
//! the Host and Origin headers so a web page cannot reach it through DNS
//! rebinding, and wants a bearer token that lives in the app's own database.
//!
//! Every change an agent makes is an ordinary save: a new version with a note
//! that says which agent made it, kept with a copy of the project so the user
//! can put any version back.

use std::collections::{HashMap, VecDeque};
use std::sync::Mutex;

use serde::Serialize;
use tauri::{AppHandle, Emitter, Manager, State};

use crate::db;
use crate::error::Result;
use crate::settings;
use crate::state::AppState;

pub mod bridge;
mod server;
pub mod stdio;
mod tools;

/// Where on the port the endpoint is.
pub const ENDPOINT_PATH: &str = "/mcp";

/// How much activity Settings can show.
const ACTIVITY_KEPT: usize = 40;

#[derive(Default)]
pub struct Mcp {
    /// The listening server, when there is one. An async lock: starting and
    /// stopping wait on sockets.
    running: tokio::sync::Mutex<Option<server::Running>>,
    status: Mutex<Status>,
    /// What each connected agent called itself when it said hello.
    sessions: Mutex<HashMap<String, Client>>,
    activity: Mutex<VecDeque<Activity>>,
    /// The token requests must carry, read once rather than per request.
    token: Mutex<Option<String>>,
    pub(crate) bridge: bridge::Pending,
    /// The project the editor holds unsaved changes to, if any.
    editing: Mutex<Option<String>>,
}

#[derive(Debug, Clone, Default, Serialize)]
struct Status {
    running: bool,
    error: Option<String>,
}

#[derive(Debug, Clone)]
pub struct Client {
    pub name: String,
}

/// One tool call, for the list in Settings.
#[derive(Debug, Clone, Serialize)]
pub struct Activity {
    pub at: i64,
    pub client: String,
    pub tool: String,
    pub ok: bool,
    pub detail: String,
}

/// Everything Settings shows about the server.
#[derive(Debug, Clone, Serialize)]
pub struct Overview {
    enabled: bool,
    allow_writes: bool,
    running: bool,
    port: u16,
    url: String,
    error: Option<String>,
    token: String,
    /// The program an MCP client launches for the stdio relay.
    command: String,
    clients: Vec<String>,
    activity: Vec<Activity>,
}

impl Mcp {
    pub fn editing(&self) -> Option<String> {
        self.editing.lock().unwrap_or_else(|e| e.into_inner()).clone()
    }

    fn token(&self) -> Option<String> {
        self.token.lock().unwrap_or_else(|e| e.into_inner()).clone()
    }

    fn client(&self, session: Option<&str>) -> Client {
        session
            .and_then(|s| self.sessions.lock().unwrap_or_else(|e| e.into_inner()).get(s).cloned())
            .unwrap_or_else(|| Client { name: "An agent".into() })
    }
}

/// The token agents must present, made on first use.
fn ensure_token(state: &AppState) -> Result<String> {
    let token = state.db(|c| {
        if let Some(t) = db::get_setting(c, "mcp_token")?.filter(|t| t.len() >= 32) {
            return Ok(t);
        }
        let t = new_token();
        db::set_setting(c, "mcp_token", Some(&t))?;
        Ok(t)
    })?;
    *state.mcp.token.lock().unwrap_or_else(|e| e.into_inner()) = Some(token.clone());
    Ok(token)
}

/// 244 random bits, from the same generator the ids use.
fn new_token() -> String {
    format!("gsl_{}{}", uuid::Uuid::new_v4().simple(), uuid::Uuid::new_v4().simple())
}

/// Starts, stops or moves the server to match the settings. Safe to call
/// whenever they might have changed.
pub async fn apply(app: AppHandle) {
    let state = app.state::<AppState>();
    let s = state.db(|c| settings::load(c)).unwrap_or_default();
    let mut running = state.mcp.running.lock().await;

    // Already listening where it should: nothing to do.
    let wanted = s.mcp_enabled.then_some(s.mcp_port);
    if wanted.is_some() && running.as_ref().map(|r| r.port) == wanted {
        drop(running);
        emit_overview(&app);
        return;
    }
    if let Some(r) = running.take() {
        r.stop().await;
        log::info!("mcp: stopped");
    }

    let status = match wanted {
        None => Status::default(),
        Some(port) => match ensure_token(&state) {
            Err(e) => Status { running: false, error: Some(format!("Couldn't prepare the access token: {e}")) },
            Ok(_) => match server::start(app.clone(), port).await {
                Ok(r) => {
                    log::info!("mcp: listening on 127.0.0.1:{port}");
                    *running = Some(r);
                    Status { running: true, error: None }
                }
                Err(e) => {
                    log::warn!("mcp: {e}");
                    Status { running: false, error: Some(e) }
                }
            },
        },
    };
    *state.mcp.status.lock().unwrap_or_else(|e| e.into_inner()) = status;
    drop(running);
    emit_overview(&app);
}

fn overview(app: &AppHandle) -> Overview {
    let state = app.state::<AppState>();
    let s = state.db(|c| settings::load(c)).unwrap_or_default();
    let status = state.mcp.status.lock().unwrap_or_else(|e| e.into_inner()).clone();
    let token = state.mcp.token().or_else(|| ensure_token(&state).ok()).unwrap_or_default();
    let mut clients: Vec<String> =
        state.mcp.sessions.lock().unwrap_or_else(|e| e.into_inner()).values().map(|c| c.name.clone()).collect();
    clients.sort();
    clients.dedup();
    let activity: Vec<Activity> = state.mcp.activity.lock().unwrap_or_else(|e| e.into_inner()).iter().cloned().collect();
    Overview {
        enabled: s.mcp_enabled,
        allow_writes: s.mcp_allow_writes,
        running: status.running,
        port: s.mcp_port,
        url: format!("http://127.0.0.1:{}{}", s.mcp_port, ENDPOINT_PATH),
        error: status.error,
        token,
        command: launch_command(),
        clients,
        activity,
    }
}

fn emit_overview(app: &AppHandle) {
    let _ = app.emit("app://mcp", overview(app));
}

/// What an MCP client should run for the stdio relay: this program. An
/// AppImage runs from a mount that changes every launch, so it names the
/// AppImage file itself.
fn launch_command() -> String {
    if let Some(appimage) = std::env::var_os("APPIMAGE").filter(|v| !v.is_empty()) {
        return appimage.to_string_lossy().into();
    }
    std::env::current_exe().map(|p| p.to_string_lossy().into()).unwrap_or_else(|_| "gearswaplab".into())
}

pub(crate) fn record(app: &AppHandle, activity: Activity) {
    {
        let state = app.state::<AppState>();
        let mut log = state.mcp.activity.lock().unwrap_or_else(|e| e.into_inner());
        log.push_front(activity);
        log.truncate(ACTIVITY_KEPT);
    }
    emit_overview(app);
}

/// Tells the window a project changed underneath it, and who changed it.
pub(crate) fn project_changed(app: &AppHandle, project_id: &str, version: i64, name: &str, by: Option<&str>) {
    let _ = app.emit(
        "app://project-changed",
        serde_json::json!({ "project_id": project_id, "version": version, "name": name, "by": by }),
    );
}

// ---------------------------------------------------------------- commands

#[tauri::command]
pub fn mcp_status(app: AppHandle) -> Overview {
    overview(&app)
}

/// A new token, for when the old one went somewhere it shouldn't have. Every
/// agent configured with the old one has to be given the new one, except the
/// stdio relay, which reads it from here each time it starts.
#[tauri::command(async)]
pub fn mcp_regenerate_token(app: AppHandle, state: State<'_, AppState>) -> Result<Overview> {
    let token = new_token();
    state.db(|c| db::set_setting(c, "mcp_token", Some(&token)))?;
    *state.mcp.token.lock().unwrap_or_else(|e| e.into_inner()) = Some(token);
    state.mcp.sessions.lock().unwrap_or_else(|e| e.into_inner()).clear();
    emit_overview(&app);
    Ok(overview(&app))
}

/// The editor says which project it holds unsaved changes to, so an agent
/// about to change that project can be told.
#[tauri::command]
pub fn mcp_set_editing(state: State<'_, AppState>, project_id: Option<String>) {
    *state.mcp.editing.lock().unwrap_or_else(|e| e.into_inner()) = project_id;
}
