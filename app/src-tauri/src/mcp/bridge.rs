//! Asking the window.
//!
//! The Lab's code generator and its reading of flows live in the page
//! (TypeScript), where the editor needs them on every keystroke. Rather than
//! keep a second copy in Rust that could drift from the first, the server asks
//! the page: it emits `mcp://request` with an id, the page does the work and
//! answers through `mcp_bridge_reply`.

use std::collections::HashMap;
use std::sync::atomic::{AtomicU64, Ordering};
use std::sync::Mutex;
use std::time::Duration;

use serde_json::{json, Value};
use tauri::{AppHandle, Emitter, Manager, State};
use tokio::sync::oneshot;

use crate::error::{Error, Result};
use crate::state::AppState;

const ANSWER_WITHIN: Duration = Duration::from_secs(15);

type Reply = std::result::Result<Value, String>;

#[derive(Default)]
pub struct Pending {
    next: AtomicU64,
    waiting: Mutex<HashMap<u64, oneshot::Sender<Reply>>>,
}

impl Pending {
    fn waiting(&self) -> std::sync::MutexGuard<'_, HashMap<u64, oneshot::Sender<Reply>>> {
        self.waiting.lock().unwrap_or_else(|e| e.into_inner())
    }
}

/// Runs `op` in the page and waits for its answer.
pub async fn call(app: &AppHandle, op: &str, payload: Value) -> Result<Value> {
    let state = app.state::<AppState>();
    let pending = &state.mcp.bridge;
    let id = pending.next.fetch_add(1, Ordering::Relaxed) + 1;
    let (tx, rx) = oneshot::channel();
    pending.waiting().insert(id, tx);

    if let Err(e) = app.emit("mcp://request", json!({ "id": id, "op": op, "payload": payload })) {
        pending.waiting().remove(&id);
        return Err(e.into());
    }
    match tokio::time::timeout(ANSWER_WITHIN, rx).await {
        Ok(Ok(Ok(value))) => Ok(value),
        Ok(Ok(Err(message))) => Err(Error::msg(message)),
        _ => {
            pending.waiting().remove(&id);
            Err(Error::msg("The Gearswap Lab window didn't answer in time. Is it still open?"))
        }
    }
}

#[tauri::command]
pub fn mcp_bridge_reply(state: State<'_, AppState>, id: u64, result: Option<Value>, error: Option<String>) {
    if let Some(tx) = state.mcp.bridge.waiting().remove(&id) {
        let _ = tx.send(match error {
            Some(message) => Err(message),
            None => Ok(result.unwrap_or(Value::Null)),
        });
    }
}
