//! Application error types.

use std::collections::HashMap;
use std::fmt;

use serde::{Deserialize, Serialize};

use crate::utils::log_redact;

/// Application error that can be serialized for Tauri commands.
#[derive(Debug)]
pub struct AppError {
    payload: HashMap<String, String>,
    kind: ErrorKind,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum ErrorKind {
    /// Instance not found
    InstanceNotFound,
    /// Instance is currently running
    InstanceRunning,
    /// Instance is not running
    InstanceNotRunning,
    /// Version not found or not installed
    VersionNotFound,
    /// Version is in use by an instance
    VersionInUse,
    /// Download was cancelled by the user
    DownloadCancelled,
    /// Configuration error
    Config,
    /// File system error
    Io,
    /// Network error
    Network,
    /// Python runtime error
    Python,
    /// Python is not installed
    PythonNotInstalled,
    /// Process error
    Process,
    /// Target is locked by other processes
    ProcessLocking,
    /// Port is occupied
    PortOccupied,
    /// Host address is invalid or not available
    InvalidHost,
    /// Instance startup timed out
    StartupTimeout,
    /// Backup error
    Backup,
    /// GitHub API error
    GitHub,
    /// Launcher self-update error
    LauncherUpdate,
    /// General error
    Other,
}

impl ErrorKind {
    pub fn code(&self) -> u32 {
        match self {
            Self::InstanceNotFound => 1001,
            Self::InstanceRunning => 1002,
            Self::InstanceNotRunning => 1003,
            Self::VersionNotFound => 1004,
            Self::VersionInUse => 1005,
            Self::DownloadCancelled => 1006,
            Self::Config => 2001,
            Self::Io => 2002,
            Self::Network => 2003,
            Self::Python => 3001,
            Self::PythonNotInstalled => 3002,
            Self::Process => 3003,
            Self::PortOccupied => 3004,
            Self::StartupTimeout => 3005,
            Self::ProcessLocking => 3006,
            Self::InvalidHost => 3007,
            Self::Backup => 4001,
            Self::GitHub => 4002,
            Self::LauncherUpdate => 5001,
            Self::Other => 9999,
        }
    }
}

impl AppError {
    pub fn new(kind: ErrorKind, payload: HashMap<String, String>) -> Self {
        Self { payload, kind }
    }

    /// Create an error with a single "detail" key from a non-empty string,
    /// or an empty payload if the string is empty.
    fn with_detail(kind: ErrorKind, detail: impl Into<String>) -> Self {
        let detail = detail.into();
        let payload = if detail.is_empty() {
            HashMap::new()
        } else {
            HashMap::from([("detail".to_string(), detail)])
        };
        Self::new(kind, payload)
    }

    pub fn instance_not_found(id: &str) -> Self {
        Self::new(
            ErrorKind::InstanceNotFound,
            HashMap::from([("id".to_string(), id.to_string())]),
        )
    }

    pub fn instance_running() -> Self {
        Self::new(ErrorKind::InstanceRunning, HashMap::new())
    }

    pub fn instance_not_running() -> Self {
        Self::new(ErrorKind::InstanceNotRunning, HashMap::new())
    }

    pub fn version_not_found(version: &str) -> Self {
        Self::new(
            ErrorKind::VersionNotFound,
            HashMap::from([("version".to_string(), version.to_string())]),
        )
    }

    pub fn version_in_use(version: &str, instance_name: &str) -> Self {
        Self::new(
            ErrorKind::VersionInUse,
            HashMap::from([
                ("version".to_string(), version.to_string()),
                ("instance".to_string(), instance_name.to_string()),
            ]),
        )
    }

    pub fn download_cancelled() -> Self {
        Self::new(ErrorKind::DownloadCancelled, HashMap::new())
    }

    /// A downloaded file did not match its published size or checksum.
    ///
    /// The payload keeps machine-readable fields so the frontend can localize
    /// the message later; `detail` stays an English diagnostic.
    pub fn download_integrity(check: &str, expected: &str, actual: &str) -> Self {
        Self::new(
            ErrorKind::Network,
            HashMap::from([
                ("reason".to_string(), "download_integrity".to_string()),
                ("check".to_string(), check.to_string()),
                ("expected".to_string(), expected.to_string()),
                ("actual".to_string(), actual.to_string()),
                (
                    "detail".to_string(),
                    format!(
                        "Download integrity check failed ({check}): expected {expected}, got {actual}"
                    ),
                ),
            ]),
        )
    }

    /// Whether this error is an integrity mismatch from a download check.
    pub fn is_download_integrity(&self) -> bool {
        self.kind == ErrorKind::Network
            && self.payload.get("reason").map(String::as_str) == Some("download_integrity")
    }

    pub fn config(message: impl Into<String>) -> Self {
        Self::with_detail(ErrorKind::Config, message)
    }

    pub fn io(message: impl Into<String>) -> Self {
        Self::with_detail(ErrorKind::Io, message)
    }

    pub fn network(message: impl Into<String>) -> Self {
        Self::with_detail(ErrorKind::Network, message)
    }

    pub fn network_with_url(url: &str, detail: impl Into<String>) -> Self {
        Self::new(
            ErrorKind::Network,
            HashMap::from([
                ("url".to_string(), url.to_string()),
                ("detail".to_string(), detail.into()),
            ]),
        )
    }

    pub fn python(message: impl Into<String>) -> Self {
        Self::with_detail(ErrorKind::Python, message)
    }

    pub fn python_not_installed() -> Self {
        Self::new(ErrorKind::PythonNotInstalled, HashMap::new())
    }

    pub fn process(message: impl Into<String>) -> Self {
        Self::with_detail(ErrorKind::Process, message)
    }

    pub fn process_locking(message: impl Into<String>) -> Self {
        Self::with_detail(ErrorKind::ProcessLocking, message)
    }

    pub fn port_occupied(port: u16) -> Self {
        Self::new(
            ErrorKind::PortOccupied,
            HashMap::from([("port".to_string(), port.to_string())]),
        )
    }

    pub fn invalid_host(host: impl Into<String>) -> Self {
        Self::with_detail(ErrorKind::InvalidHost, host)
    }

    pub fn startup_timeout() -> Self {
        Self::new(ErrorKind::StartupTimeout, HashMap::new())
    }

    /// Attach a bounded, pre-redacted recent-log tail so the frontend can show
    /// what the instance printed last. The tail travels under the `log_tail`
    /// payload key, separate from the human-readable `detail`.
    pub fn with_log_tail(mut self, tail: Vec<String>) -> Self {
        if !tail.is_empty() {
            self.payload.insert("log_tail".to_string(), tail.join("\n"));
        }
        self
    }

    pub fn backup(message: impl Into<String>) -> Self {
        Self::with_detail(ErrorKind::Backup, message)
    }

    pub fn github(message: impl Into<String>) -> Self {
        Self::with_detail(ErrorKind::GitHub, message)
    }

    pub fn launcher_update() -> Self {
        Self::new(ErrorKind::LauncherUpdate, std::collections::HashMap::new())
    }

    pub fn other(message: impl Into<String>) -> Self {
        Self::with_detail(ErrorKind::Other, message)
    }

    pub fn kind(&self) -> ErrorKind {
        self.kind
    }

    /// Primary user-facing detail, if the error carries one.
    pub fn detail(&self) -> &str {
        self.payload
            .get("detail")
            .map(String::as_str)
            .unwrap_or_default()
    }
}

impl fmt::Display for AppError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        if self.payload.is_empty() {
            write!(f, "{:?}", self.kind)
        } else {
            let pairs: Vec<String> = self
                .payload
                .iter()
                .map(|(k, v)| format!("{}={}", k, v))
                .collect();
            write!(f, "{:?}: {}", self.kind, pairs.join(", "))
        }
    }
}

impl std::error::Error for AppError {}

impl Serialize for AppError {
    fn serialize<S>(&self, serializer: S) -> std::result::Result<S::Ok, S::Error>
    where
        S: serde::Serializer,
    {
        use serde::ser::SerializeStruct as _;
        let mut s = serializer.serialize_struct("AppError", 2)?;
        s.serialize_field("code", &self.kind.code())?;
        s.serialize_field("payload", &self.payload)?;
        s.end()
    }
}

impl From<std::io::Error> for AppError {
    fn from(err: std::io::Error) -> Self {
        Self::io(err.to_string())
    }
}

impl From<toml::de::Error> for AppError {
    fn from(err: toml::de::Error) -> Self {
        Self::config(err.to_string())
    }
}

impl From<toml::ser::Error> for AppError {
    fn from(err: toml::ser::Error) -> Self {
        Self::config(err.to_string())
    }
}

impl From<reqwest::Error> for AppError {
    fn from(err: reqwest::Error) -> Self {
        Self::network(log_redact::redact_text(&err.to_string()))
    }
}

impl From<zip::result::ZipError> for AppError {
    fn from(err: zip::result::ZipError) -> Self {
        Self::io(err.to_string())
    }
}

impl From<walkdir::Error> for AppError {
    fn from(err: walkdir::Error) -> Self {
        Self::io(err.to_string())
    }
}

impl From<serde_json::Error> for AppError {
    fn from(err: serde_json::Error) -> Self {
        Self::config(err.to_string())
    }
}

/// Convenient Result type alias.
pub type Result<T> = std::result::Result<T, AppError>;

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::Value;

    fn serialized(error: AppError) -> std::result::Result<Value, serde_json::Error> {
        serde_json::to_value(error)
    }

    #[test]
    fn error_codes_match_the_frontend_contract() {
        let cases = [
            (ErrorKind::InstanceNotFound, 1001),
            (ErrorKind::InstanceRunning, 1002),
            (ErrorKind::InstanceNotRunning, 1003),
            (ErrorKind::VersionNotFound, 1004),
            (ErrorKind::VersionInUse, 1005),
            (ErrorKind::DownloadCancelled, 1006),
            (ErrorKind::Config, 2001),
            (ErrorKind::Io, 2002),
            (ErrorKind::Network, 2003),
            (ErrorKind::Python, 3001),
            (ErrorKind::PythonNotInstalled, 3002),
            (ErrorKind::Process, 3003),
            (ErrorKind::PortOccupied, 3004),
            (ErrorKind::StartupTimeout, 3005),
            (ErrorKind::ProcessLocking, 3006),
            (ErrorKind::InvalidHost, 3007),
            (ErrorKind::Backup, 4001),
            (ErrorKind::GitHub, 4002),
            (ErrorKind::LauncherUpdate, 5001),
            (ErrorKind::Other, 9999),
        ];

        for (kind, code) in cases {
            assert_eq!(kind.code(), code);
        }
    }

    #[test]
    fn serialization_keeps_code_and_payload_shape() -> std::result::Result<(), serde_json::Error> {
        let value = serialized(AppError::version_in_use("v4.0.0", "Demo"))?;

        assert_eq!(value.get("code").and_then(Value::as_u64), Some(1005));
        let payload = value.get("payload").and_then(Value::as_object);
        assert_eq!(
            payload
                .and_then(|map| map.get("version"))
                .and_then(Value::as_str),
            Some("v4.0.0")
        );
        assert_eq!(
            payload
                .and_then(|map| map.get("instance"))
                .and_then(Value::as_str),
            Some("Demo")
        );
        Ok(())
    }

    #[test]
    fn empty_detail_produces_an_empty_payload() -> std::result::Result<(), serde_json::Error> {
        let value = serialized(AppError::io(""))?;
        let payload = value.get("payload").and_then(Value::as_object);

        assert_eq!(value.get("code").and_then(Value::as_u64), Some(2002));
        assert_eq!(payload.map(|map| map.len()), Some(0));
        Ok(())
    }

    #[test]
    fn io_error_converts_to_io_kind_with_detail() {
        let error: AppError =
            std::io::Error::new(std::io::ErrorKind::NotFound, "missing file").into();
        assert_eq!(error.kind(), ErrorKind::Io);
        assert_eq!(
            error.payload.get("detail").map(String::as_str),
            Some("missing file")
        );
    }

    #[test]
    fn display_includes_kind_and_payload_pairs() {
        assert_eq!(
            AppError::download_cancelled().to_string(),
            "DownloadCancelled"
        );
        assert_eq!(
            AppError::instance_not_found("abc").to_string(),
            "InstanceNotFound: id=abc"
        );
    }
}
