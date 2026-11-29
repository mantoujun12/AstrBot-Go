use std::sync::OnceLock;

use chrono::Local;
use serde::Serialize;
use tokio::sync::broadcast;

use crate::utils::log_redact;

/// Log entry pushed to frontend via Tauri events.
#[derive(Clone, Serialize)]
pub(crate) struct LogEntry {
    /// "system" or an instance id.
    pub source: String,
    /// "debug" | "info" | "warn" | "error"
    pub level: String,
    pub message: String,
    /// ISO 8601 timestamp.
    pub timestamp: String,
}

static LOG_SENDER: OnceLock<broadcast::Sender<LogEntry>> = OnceLock::new();

/// Initialize global log channel and return a sender clone.
///
/// Delegates to [`get_log_sender`] so the channel is created and stored in a
/// single step; a check-then-`set` here could race a concurrent
/// `get_log_sender()` into returning a sender that is never stored.
pub(crate) fn init_log_channel() -> broadcast::Sender<LogEntry> {
    get_log_sender().clone()
}

/// Get global log sender (lazily initialized).
pub(crate) fn get_log_sender() -> &'static broadcast::Sender<LogEntry> {
    LOG_SENDER.get_or_init(|| {
        let (sender, _) = broadcast::channel(512);
        sender
    })
}

/// Dispatch a log entry: mirror it into the diagnostic ring, then broadcast.
///
/// Both `emit_log` and the launcher-log fern target funnel through here so the
/// recent-line ring stays fresh for every source, including `system`. The
/// message is redacted once here: every sink (ring, persisted file, webview
/// broadcast) must stay free of URL credentials and query parameters.
pub(crate) fn dispatch_entry(entry: LogEntry) {
    let entry = LogEntry {
        message: log_redact::redact_text(&entry.message),
        ..entry
    };
    crate::utils::log_persist::record_recent(&entry);
    let _ = get_log_sender().send(entry);
}

/// Emit a log entry into the global channel.
pub(crate) fn emit_log(source: &str, level: &str, message: &str) {
    dispatch_entry(LogEntry {
        source: source.to_string(),
        level: level.to_string(),
        message: message.to_string(),
        timestamp: Local::now().to_rfc3339(),
    });
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    #[allow(clippy::expect_used)]
    fn dispatch_entry_redacts_broadcast_and_ring_messages() {
        let source = format!("redacttest{}", uuid::Uuid::new_v4().simple());
        let mut rx = get_log_sender().subscribe();
        dispatch_entry(LogEntry {
            source: source.clone(),
            level: "error".to_string(),
            message: "request failed for https://alice:secret@example.com/a?token=x".to_string(),
            timestamp: Local::now().to_rfc3339(),
        });

        let received = rx
            .try_recv()
            .expect("the dispatched entry reaches the broadcast");
        assert_eq!(received.message, "request failed for https://example.com/a");

        let tail = crate::utils::log_persist::recent_tail(&source, 1);
        assert!(tail
            .iter()
            .any(|line| line.contains("https://example.com/a")));
        assert!(tail.iter().all(|line| !line.contains("secret")));
    }
}
