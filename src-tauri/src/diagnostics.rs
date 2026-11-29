//! Redacted diagnostics bundle export.
//!
//! Builds a zip the user can attach to bug reports: launcher and instance
//! logs (already redacted at write time, redacted again here), redacted
//! snapshots of `config.json` and `manifest.json` (passwords live in the OS
//! keychain, and the JSON fields are blanked again defensively; proxy URL
//! credentials are stripped), and component/version info. Live health-check
//! reports are not included: they spawn per-instance probes and are not
//! cheaply available.

use std::fs;
use std::io::Write as _;
use std::path::{Path, PathBuf};

use serde::Serialize;

use crate::component;
use crate::config::{load_config, load_manifest};
use crate::error::{AppError, Result};
use crate::utils::fs_ops::{create_unique_sibling_file, replace_file_atomically};
use crate::utils::log_persist::sanitize_source;
use crate::utils::log_redact;
use crate::utils::paths::get_data_dir;

#[derive(Debug, Clone, Serialize)]
pub struct DiagnosticsSummary {
    pub path: String,
    pub file_count: u32,
    pub total_bytes: u64,
}

/// Strip credentials from a proxy URL. Handles both full URLs and the
/// `user:pass@host` shorthand, which `url_for_log` cannot parse.
fn redact_proxy_url(raw: &str) -> String {
    let trimmed = raw.trim();
    if trimmed.is_empty() {
        return String::new();
    }
    if trimmed.contains("://") {
        return log_redact::url_for_log(trimmed);
    }
    match trimmed.rsplit_once('@') {
        Some((_, host)) => format!("***@{host}"),
        None => trimmed.to_string(),
    }
}

fn redacted_config_json() -> Result<String> {
    let config = load_config()?;
    let mut snapshot = (*config).clone();
    // Passwords are keychain-backed; the JSON field is blanked again so a
    // legacy plaintext value can never leak into a shared bundle.
    snapshot.proxy_password = String::new();
    snapshot.proxy_url = redact_proxy_url(&snapshot.proxy_url);
    serde_json::to_string_pretty(&snapshot).map_err(AppError::from)
}

fn redacted_manifest_json() -> Result<String> {
    let manifest = load_manifest()?;
    let mut snapshot = (*manifest).clone();
    for instance in snapshot.instances.values_mut() {
        instance.dashboard_password = String::new();
    }
    serde_json::to_string_pretty(&snapshot).map_err(AppError::from)
}

fn info_json() -> Result<String> {
    let info = serde_json::json!({
        "app_version": env!("CARGO_PKG_VERSION"),
        "os": std::env::consts::OS,
        "arch": std::env::consts::ARCH,
        "generated_at": chrono::Local::now().to_rfc3339(),
        "components": component::build_components_snapshot(),
    });
    serde_json::to_string_pretty(&info).map_err(AppError::from)
}

/// Split a log file name into `(source, is_current_generation)`. Only names
/// this feature could have written are accepted.
fn classify_log_file_name(name: &str) -> Option<(String, bool)> {
    let stem = name.strip_suffix(".log")?;
    if let Some(source) = sanitize_source(stem) {
        return Some((source, true));
    }
    let (source, generation) = stem.rsplit_once('.')?;
    let source = sanitize_source(source)?;
    let generation: u32 = generation.parse().ok()?;
    if generation >= 1 {
        Some((source, false))
    } else {
        None
    }
}

/// Every generation of the launcher (`system`) log plus the current
/// generation of each instance log. Returns `(file name, path)` pairs.
fn collect_log_files() -> Vec<(String, PathBuf)> {
    let dir = get_data_dir().join("logs");
    let Ok(read_dir) = fs::read_dir(&dir) else {
        return Vec::new();
    };
    let mut files: Vec<(String, PathBuf)> = Vec::new();
    for entry in read_dir.flatten() {
        if !entry.file_type().is_ok_and(|kind| kind.is_file()) {
            continue;
        }
        let Some(name) = entry.file_name().to_str().map(str::to_string) else {
            continue;
        };
        let Some((source, is_current)) = classify_log_file_name(&name) else {
            continue;
        };
        if source != "system" && !is_current {
            continue;
        }
        files.push((name, entry.path()));
    }
    files.sort();
    files
}

fn add_text_entry(
    writer: &mut zip::ZipWriter<fs::File>,
    name: &str,
    content: &str,
    options: zip::write::SimpleFileOptions,
) -> Result<()> {
    writer
        .start_file(name, options)
        .map_err(|e| AppError::io(e.to_string()))?;
    writer
        .write_all(content.as_bytes())
        .map_err(|e| AppError::io(e.to_string()))?;
    Ok(())
}

fn write_bundle(file: fs::File) -> Result<u32> {
    let mut writer = zip::ZipWriter::new(file);
    let options = zip::write::SimpleFileOptions::default();
    let mut count: u32 = 0;

    add_text_entry(&mut writer, "info.json", &info_json()?, options)?;
    count += 1;
    add_text_entry(
        &mut writer,
        "config.json",
        &redacted_config_json()?,
        options,
    )?;
    count += 1;
    add_text_entry(
        &mut writer,
        "manifest.json",
        &redacted_manifest_json()?,
        options,
    )?;
    count += 1;

    for (name, path) in collect_log_files() {
        let content = match fs::read(&path) {
            Ok(bytes) => String::from_utf8_lossy(&bytes).into_owned(),
            Err(error) => {
                // One unreadable log must not abort the whole export.
                log::warn!(
                    "Skipping unreadable log file {}: {}",
                    log_redact::path_name(&path),
                    error
                );
                continue;
            }
        };
        let redacted = log_redact::redact_text(&content);
        add_text_entry(&mut writer, &format!("logs/{name}"), &redacted, options)?;
        count += 1;
    }

    let file = writer
        .finish()
        .map_err(|e| AppError::io(format!("Failed to finalize diagnostics bundle: {e}")))?;
    file.sync_all()
        .map_err(|e| AppError::io(format!("Failed to flush diagnostics bundle: {e}")))?;
    Ok(count)
}

fn validate_destination(dest: &Path) -> Result<()> {
    if dest.as_os_str().is_empty() {
        return Err(AppError::other("Diagnostics destination is empty"));
    }
    if !dest.is_absolute() {
        return Err(AppError::other(
            "Diagnostics destination must be an absolute path",
        ));
    }
    if dest.is_dir() {
        return Err(AppError::other(
            "Diagnostics destination is an existing directory",
        ));
    }
    let parent_is_dir = dest.parent().is_some_and(Path::is_dir);
    if !parent_is_dir {
        return Err(AppError::other(
            "Diagnostics destination directory does not exist",
        ));
    }
    Ok(())
}

/// Build the bundle next to the destination, then move it into place
/// atomically so a failed export never leaves a partial zip behind.
pub(crate) fn export_diagnostics_bundle(dest: &Path) -> Result<DiagnosticsSummary> {
    validate_destination(dest)?;
    let (temp_path, file) = create_unique_sibling_file(dest, "zip")?;
    let file_count = match write_bundle(file) {
        Ok(count) => count,
        Err(error) => {
            let _ = fs::remove_file(&temp_path);
            return Err(error);
        }
    };
    if let Err(error) = replace_file_atomically(&temp_path, dest) {
        let _ = fs::remove_file(&temp_path);
        return Err(error);
    }
    let total_bytes = fs::metadata(dest).map(|meta| meta.len()).unwrap_or(0);
    Ok(DiagnosticsSummary {
        path: dest.display().to_string(),
        file_count,
        total_bytes,
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn proxy_url_credentials_are_stripped() {
        assert_eq!(
            redact_proxy_url("http://alice:secret@proxy.example:8080/path?key=1"),
            "http://proxy.example:8080/path"
        );
        assert_eq!(
            redact_proxy_url("alice:secret@proxy.example:8080"),
            "***@proxy.example:8080"
        );
        assert_eq!(redact_proxy_url("proxy.example"), "proxy.example");
        assert_eq!(redact_proxy_url(""), "");
    }

    #[test]
    fn log_file_names_are_classified_strictly() {
        assert_eq!(
            classify_log_file_name("system.log"),
            Some(("system".to_string(), true))
        );
        assert_eq!(
            classify_log_file_name("system.2.log"),
            Some(("system".to_string(), false))
        );
        assert_eq!(
            classify_log_file_name("abc123.log"),
            Some(("abc123".to_string(), true))
        );
        assert_eq!(classify_log_file_name("../escape.log"), None);
        assert_eq!(classify_log_file_name("a b.log"), None);
        assert_eq!(classify_log_file_name("system.log.bak"), None);
        assert_eq!(classify_log_file_name("system.0.log"), None);
    }
}
