//! Preferences, kept in the database beside the projects so one folder holds
//! everything the app knows.

use serde::{Deserialize, Serialize};

use crate::db;
use crate::error::{Error, Result};
use rusqlite::Connection;

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq)]
pub struct Settings {
    /// The GearSwap `data` folder, for exporting straight into it.
    pub gearswap_dir: Option<String>,
    /// Look for a newer version when the app starts, and now and then after.
    pub check_updates: bool,
    /// Download a found update in the background, ready for the next restart.
    pub auto_download_updates: bool,
    /// "system", "light" or "dark".
    pub theme: String,
    /// Run the MCP server, so an agent of the user's own can work with their
    /// projects. Off until they turn it on.
    #[serde(default)]
    pub mcp_enabled: bool,
    /// Let agents change projects, not only read them.
    #[serde(default = "yes")]
    pub mcp_allow_writes: bool,
    /// The loopback port the MCP server listens on.
    #[serde(default = "default_mcp_port")]
    pub mcp_port: u16,
}

pub const DEFAULT_MCP_PORT: u16 = 7531;

fn yes() -> bool {
    true
}

fn default_mcp_port() -> u16 {
    DEFAULT_MCP_PORT
}

impl Default for Settings {
    fn default() -> Self {
        Settings {
            gearswap_dir: None,
            check_updates: true,
            auto_download_updates: true,
            theme: "system".into(),
            mcp_enabled: false,
            mcp_allow_writes: true,
            mcp_port: DEFAULT_MCP_PORT,
        }
    }
}

fn flag(v: Option<String>, default: bool) -> bool {
    v.map(|s| s == "1").unwrap_or(default)
}

pub fn load(conn: &Connection) -> Result<Settings> {
    let d = Settings::default();
    Ok(Settings {
        gearswap_dir: db::get_setting(conn, "gearswap_dir")?.filter(|s| !s.trim().is_empty()),
        check_updates: flag(db::get_setting(conn, "check_updates")?, d.check_updates),
        auto_download_updates: flag(db::get_setting(conn, "auto_download_updates")?, d.auto_download_updates),
        theme: db::get_setting(conn, "theme")?.unwrap_or(d.theme),
        mcp_enabled: flag(db::get_setting(conn, "mcp_enabled")?, d.mcp_enabled),
        mcp_allow_writes: flag(db::get_setting(conn, "mcp_allow_writes")?, d.mcp_allow_writes),
        mcp_port: db::get_setting(conn, "mcp_port")?.and_then(|p| p.parse().ok()).unwrap_or(d.mcp_port),
    })
}

pub fn save(conn: &Connection, s: &Settings) -> Result<Settings> {
    if !matches!(s.theme.as_str(), "system" | "light" | "dark") {
        return Err(Error::invalid("The theme is system, light or dark."));
    }
    if s.mcp_port < 1024 {
        return Err(Error::invalid("Pick a port from 1024 up: lower ones need administrator rights."));
    }
    let dir = s.gearswap_dir.as_deref().map(str::trim).filter(|d| !d.is_empty());
    if let Some(d) = dir {
        if !std::path::Path::new(d).is_dir() {
            return Err(Error::invalid(format!("{d} is not a folder.")));
        }
    }
    db::set_setting(conn, "gearswap_dir", dir)?;
    db::set_setting(conn, "check_updates", Some(if s.check_updates { "1" } else { "0" }))?;
    db::set_setting(conn, "auto_download_updates", Some(if s.auto_download_updates { "1" } else { "0" }))?;
    db::set_setting(conn, "theme", Some(&s.theme))?;
    db::set_setting(conn, "mcp_enabled", Some(if s.mcp_enabled { "1" } else { "0" }))?;
    db::set_setting(conn, "mcp_allow_writes", Some(if s.mcp_allow_writes { "1" } else { "0" }))?;
    db::set_setting(conn, "mcp_port", Some(&s.mcp_port.to_string()))?;
    load(conn)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn defaults_then_round_trip() {
        let c = db::open_in_memory().unwrap();
        assert_eq!(load(&c).unwrap(), Settings::default());
        let dir = std::env::temp_dir().to_string_lossy().to_string();
        let s = Settings {
            gearswap_dir: Some(dir.clone()),
            check_updates: false,
            auto_download_updates: false,
            theme: "dark".into(),
            mcp_enabled: true,
            mcp_allow_writes: false,
            mcp_port: 9000,
        };
        assert_eq!(save(&c, &s).unwrap(), s);
        assert!(save(&c, &Settings { theme: "neon".into(), ..Settings::default() }).is_err());
        assert!(save(&c, &Settings { mcp_port: 80, ..Settings::default() }).is_err());
        assert!(save(&c, &Settings { gearswap_dir: Some("/no/such/folder/here".into()), ..Settings::default() }).is_err());
    }
}
