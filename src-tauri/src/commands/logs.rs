//! Log history and diagnostics commands.

use crate::diagnostics::{self, DiagnosticsSummary};
use crate::error::{AppError, Result};
use crate::utils::log_bus::LogEntry;
use crate::utils::log_persist;

const DEFAULT_TAIL_LINES: u32 = 500;
const MAX_TAIL_LINES: u32 = 2000;

/// The most recent persisted log entries for a source (`system` or an
/// instance id), oldest first, across rotation generations. Unknown or
/// invalid sources return an empty list.
#[tauri::command]
pub async fn get_instance_logs(source: String, tail_lines: Option<u32>) -> Result<Vec<LogEntry>> {
    let tail = tail_lines
        .unwrap_or(DEFAULT_TAIL_LINES)
        .clamp(1, MAX_TAIL_LINES) as usize;
    tokio::task::spawn_blocking(move || log_persist::read_history(&source, tail))
        .await
        .map_err(|e| AppError::process(format!("Log history task panicked: {e}")))
}

/// Build a redacted diagnostics bundle zip at the user-picked destination.
#[tauri::command]
pub async fn export_diagnostics_bundle(destination: String) -> Result<DiagnosticsSummary> {
    let dest = std::path::PathBuf::from(destination.trim());
    tokio::task::spawn_blocking(move || diagnostics::export_diagnostics_bundle(&dest))
        .await
        .map_err(|e| AppError::process(format!("Diagnostics export task panicked: {e}")))?
}
