//! Redacted diagnostics bundle export.
//!
//! Builds a zip the user can attach to bug reports: launcher and instance
//! logs (already redacted at write time, redacted again here), redacted
//! snapshots of `config.json` and `manifest.json` (passwords live in the OS
//! keychain, and the JSON fields are blanked again defensively; proxy and
//! mirror URL credentials are stripped), and component/version info. Live health-check
//! reports are not included: they spawn per-instance probes and are not
//! cheaply available.

use std::fs;
use std::io::Write as _;
use std::path::{Path, PathBuf};

use serde::Serialize;

use crate::component;
use crate::config::{load_config, load_manifest, AppConfig};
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
    let masked = match trimmed.rsplit_once('@') {
        Some((_, host)) => format!("***@{host}"),
        None => trimmed.to_string(),
    };
    let end = masked.find(['?', '#']).unwrap_or(masked.len());
    masked[..end].to_string()
}

/// Blank keychain-backed secrets and strip credentials, query strings, and
/// fragments from every URL-bearing config field before it is written into a
/// bundle users attach to public issue reports.
fn redacted_config_snapshot(mut snapshot: AppConfig) -> AppConfig {
    // Passwords are keychain-backed; the JSON field is blanked again so a
    // legacy plaintext value can never leak into a shared bundle.
    snapshot.proxy_password = String::new();
    snapshot.proxy_url = redact_proxy_url(&snapshot.proxy_url);
    snapshot.github_proxy = redact_proxy_url(&snapshot.github_proxy);
    snapshot.pypi_mirror = redact_proxy_url(&snapshot.pypi_mirror);
    snapshot.nodejs_mirror = redact_proxy_url(&snapshot.nodejs_mirror);
    snapshot.npm_registry = redact_proxy_url(&snapshot.npm_registry);
    snapshot.python_mirror = redact_proxy_url(&snapshot.python_mirror);
    snapshot.uv_mirror = redact_proxy_url(&snapshot.uv_mirror);
    snapshot
}

fn redacted_config_json() -> Result<String> {
    let config = load_config()?;
    let snapshot = redacted_config_snapshot((*config).clone());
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
    fn config_snapshot_strips_credentials_from_every_url_field() {
        let config = AppConfig {
            proxy_password: "secret-password".to_string(),
            proxy_url: "http://alice:secret@proxy.example:8080/path?key=1#frag".to_string(),
            github_proxy: "https://bob:token@gh.example/https://github.com?token=2".to_string(),
            pypi_mirror: "https://carol:pypi-pass@pypi.example/simple?token=3".to_string(),
            nodejs_mirror: "dave:node-pass@node.example/dist".to_string(),
            npm_registry: "https://erin:npm-pass@npm.example/registry?token=4#frag".to_string(),
            python_mirror: "https://frank:python-pass@python.example/simple".to_string(),
            uv_mirror: "uv:uv-pass@uv.example/simple?token=5".to_string(),
            ..Default::default()
        };

        let redacted = redacted_config_snapshot(config);

        assert!(redacted.proxy_password.is_empty());
        assert_eq!(redacted.proxy_url, "http://proxy.example:8080/path");
        assert_eq!(
            redacted.github_proxy,
            "https://gh.example/https://github.com"
        );
        assert_eq!(redacted.pypi_mirror, "https://pypi.example/simple");
        assert_eq!(redacted.nodejs_mirror, "***@node.example/dist");
        assert_eq!(redacted.npm_registry, "https://npm.example/registry");
        assert_eq!(redacted.python_mirror, "https://python.example/simple");
        assert_eq!(redacted.uv_mirror, "***@uv.example/simple");
    }

    #[test]
    fn config_snapshot_keeps_plain_mirror_urls() {
        let config = AppConfig {
            proxy_url: "http://proxy.example:7890".to_string(),
            github_proxy: "https://gh.example/".to_string(),
            pypi_mirror: "https://pypi.tuna.tsinghua.edu.cn/simple".to_string(),
            nodejs_mirror: "https://npmmirror.com/mirrors/node/".to_string(),
            npm_registry: "https://registry.npmmirror.com".to_string(),
            python_mirror: "https://mirrors.aliyun.com/pypi/simple/".to_string(),
            uv_mirror: "https://pypi.tuna.tsinghua.edu.cn/simple".to_string(),
            ..Default::default()
        };

        let redacted = redacted_config_snapshot(config);

        assert_eq!(redacted.proxy_url, "http://proxy.example:7890/");
        assert_eq!(redacted.github_proxy, "https://gh.example/");
        assert_eq!(
            redacted.pypi_mirror,
            "https://pypi.tuna.tsinghua.edu.cn/simple"
        );
        assert_eq!(
            redacted.nodejs_mirror,
            "https://npmmirror.com/mirrors/node/"
        );
        assert_eq!(redacted.npm_registry, "https://registry.npmmirror.com/");
        assert_eq!(
            redacted.python_mirror,
            "https://mirrors.aliyun.com/pypi/simple/"
        );
        assert_eq!(
            redacted.uv_mirror,
            "https://pypi.tuna.tsinghua.edu.cn/simple"
        );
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
