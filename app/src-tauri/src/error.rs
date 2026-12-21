//! The one error type every command returns.
//!
//! The UI only ever shows an error, it never branches on one — except for the
//! few cases `code` names — so an error crosses the bridge as a message worth
//! showing and a short machine-readable code.

use serde::{Serialize, Serializer};

#[derive(Debug, thiserror::Error)]
pub enum Error {
    /// The record does not exist (or no longer does).
    #[error("{0}")]
    NotFound(String),
    /// What was sent breaks one of the rules; the message says which.
    #[error("{0}")]
    Invalid(String),
    /// The project moved on since the caller read it.
    #[error("{0}")]
    Conflict(String),
    #[error("{0}")]
    Other(String),
    #[error("database error: {0}")]
    Db(#[from] rusqlite::Error),
    #[error("{0}")]
    Io(#[from] std::io::Error),
    #[error("{0}")]
    Json(#[from] serde_json::Error),
    #[error("{0}")]
    Http(#[from] reqwest::Error),
    #[error("{0}")]
    Zip(#[from] zip::result::ZipError),
    #[error("{0}")]
    Tauri(#[from] tauri::Error),
}

impl Error {
    pub fn msg(s: impl Into<String>) -> Self {
        Error::Other(s.into())
    }

    pub fn invalid(s: impl Into<String>) -> Self {
        Error::Invalid(s.into())
    }

    pub fn code(&self) -> &'static str {
        match self {
            Error::NotFound(_) => "not_found",
            Error::Invalid(_) => "invalid",
            Error::Conflict(_) => "conflict",
            _ => "internal",
        }
    }
}

pub type Result<T, E = Error> = std::result::Result<T, E>;

#[derive(Serialize)]
struct Wire<'a> {
    code: &'a str,
    message: String,
}

impl Serialize for Error {
    fn serialize<S: Serializer>(&self, s: S) -> std::result::Result<S::Ok, S::Error> {
        Wire { code: self.code(), message: self.to_string() }.serialize(s)
    }
}
