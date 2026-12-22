//! What every command shares: the database, where the app keeps its files, an
//! HTTP client for update checks, and the updater's progress.

use std::path::PathBuf;
use std::sync::Mutex;

use rusqlite::Connection;

use crate::error::Result;
use crate::mcp::Mcp;
use crate::selfupdate::Updater;

pub struct AppState {
    pub db: Mutex<Connection>,
    pub data_dir: PathBuf,
    pub db_path: PathBuf,
    pub version: String,
    pub client: reqwest::Client,
    pub updater: Mutex<Updater>,
    /// One check or download at a time.
    pub update_lock: tokio::sync::Mutex<()>,
    /// The server agents connect to, when the user has turned it on.
    pub mcp: Mcp,
}

impl AppState {
    /// Runs `f` with the database. Held only for the call: never across a
    /// dialog or a network request.
    pub fn db<T>(&self, f: impl FnOnce(&mut Connection) -> Result<T>) -> Result<T> {
        let mut conn = self.db.lock().unwrap_or_else(|e| e.into_inner());
        f(&mut conn)
    }
}
