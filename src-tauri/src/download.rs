use std::fs;
use std::io::{Read as _, Write as _};
use std::path::{Path, PathBuf};
use std::time::{Duration, Instant};

use futures_util::StreamExt as _;
use reqwest::Client;
use sha2::Digest as _;
use tauri::{AppHandle, Emitter as _};

use crate::archive::{validate_tar_gz_archive, validate_zip_archive};
use crate::config::{with_manifest_mut, InstalledVersion};
use crate::download_control::{self, ControlState, DownloadControl};
use crate::error::{AppError, ErrorKind, Result};
use crate::github::{get_source_archive_urls, GitHubRelease};
use crate::i18n::current_locale;
use crate::tasks;
use crate::utils::fs_ops;
use crate::utils::log_redact;
use crate::utils::net::{ensure_success_status, send_get};
use crate::utils::paths::get_versions_dir;
use crate::validation::resolve_version_zip_path;

/// Download progress messages emitted to the frontend.
#[derive(Debug, Clone, Copy)]
pub enum DownloadMessage {
    Resuming,
    Cancelled,
    Paused,
    AccelerationFallback,
    Starting,
    Downloading,
    Completed,
    Extracting,
    Installed,
}

impl DownloadMessage {
    /// Translation key shared with the frontend locale catalogs.
    pub fn key(self) -> &'static str {
        match self {
            Self::Resuming => "progress.download.resuming",
            Self::Cancelled => "progress.download.cancelled",
            Self::Paused => "progress.download.paused",
            Self::AccelerationFallback => "progress.download.accelerationFallback",
            Self::Starting => "progress.download.starting",
            Self::Downloading => "progress.download.downloading",
            Self::Completed => "progress.download.completed",
            Self::Extracting => "progress.download.extracting",
            Self::Installed => "progress.download.installed",
        }
    }

    /// Chinese fallback used when the frontend cannot resolve the key.
    pub fn fallback(self) -> &'static str {
        match self {
            Self::Resuming => "继续下载",
            Self::Cancelled => "下载已取消",
            Self::Paused => "已暂停",
            Self::AccelerationFallback => "加速下载失败，正在回退直连",
            Self::Starting => "开始下载",
            Self::Downloading => "下载中",
            Self::Completed => "下载完成",
            Self::Extracting => "正在解压",
            Self::Installed => "安装完成",
        }
    }
}

#[derive(Debug, Clone, serde::Serialize)]
pub struct DownloadProgress {
    pub id: String,
    pub downloaded: u64,
    pub total: Option<u64>,
    /// Backend-computed progress percentage (0-100). `None` means unknown.
    pub progress: Option<u8>,
    /// Smoothed transfer rate in bytes per second. `None` when unknown.
    pub speed: Option<u64>,
    pub step: String,
    pub message: String,
    /// Translation key for `message`.
    pub message_key: String,
}

pub struct DownloadOptions<'a> {
    pub app_handle: &'a AppHandle,
    pub id: &'a str,
    /// Present for downloads the user may pause or cancel.
    pub control: Option<&'a DownloadControl>,
    pub task_id: Option<&'a str>,
}

pub fn emit_download_progress(
    opts: &DownloadOptions,
    downloaded: u64,
    total: Option<u64>,
    progress: Option<u8>,
    speed: Option<u64>,
    step: &str,
    message: DownloadMessage,
) -> Result<()> {
    let payload = DownloadProgress {
        id: opts.id.to_string(),
        downloaded,
        total,
        progress,
        speed,
        step: step.to_string(),
        message_key: message.key().to_string(),
        message: message.fallback().to_string(),
    };
    let _ = opts.app_handle.emit("download-progress", payload);
    tasks::handle_download_progress(
        opts.task_id,
        progress,
        step,
        message.key(),
        message.fallback(),
    )
}

/// Smoothed transfer rate derived from byte deltas between progress events.
struct SpeedMeter {
    last_bytes: u64,
    last_at: Instant,
    smoothed: f64,
}

impl SpeedMeter {
    fn new() -> Self {
        Self {
            last_bytes: 0,
            last_at: Instant::now(),
            smoothed: 0.0,
        }
    }

    /// Update the meter; returns the smoothed bytes-per-second rate.
    ///
    /// Windows shorter than 100 ms are ignored, otherwise a burst of
    /// percentage-triggered events would produce noisy spikes.
    fn update(&mut self, bytes: u64, now: Instant) -> Option<u64> {
        let elapsed = now.saturating_duration_since(self.last_at).as_secs_f64();
        if elapsed < 0.1 {
            return if self.smoothed > 0.0 {
                Some(self.smoothed.round() as u64)
            } else {
                None
            };
        }

        let instant = bytes.saturating_sub(self.last_bytes) as f64 / elapsed;
        self.smoothed = if self.smoothed > 0.0 {
            self.smoothed * 0.6 + instant * 0.4
        } else {
            instant
        };
        self.last_bytes = bytes;
        self.last_at = now;
        Some(self.smoothed.round() as u64)
    }
}

/// Emit paused/resumed state changes and block while the user has paused.
async fn checkpoint(
    control: &DownloadControl,
    opts: &DownloadOptions<'_>,
    downloaded: u64,
    total: Option<u64>,
) -> Result<()> {
    let mut paused = false;
    loop {
        match control.state() {
            ControlState::Running => {
                if paused {
                    emit_download_progress(
                        opts,
                        downloaded,
                        total,
                        compute_percent_0_99(downloaded, total),
                        None,
                        "downloading",
                        DownloadMessage::Resuming,
                    )?;
                }
                return Ok(());
            }
            ControlState::Cancelled => {
                emit_download_progress(
                    opts,
                    downloaded,
                    total,
                    compute_percent_0_99(downloaded, total),
                    Some(0),
                    "cancelled",
                    DownloadMessage::Cancelled,
                )?;
                return Err(AppError::download_cancelled());
            }
            ControlState::Paused => {
                if !paused {
                    emit_download_progress(
                        opts,
                        downloaded,
                        total,
                        compute_percent_0_99(downloaded, total),
                        Some(0),
                        "paused",
                        DownloadMessage::Paused,
                    )?;
                    paused = true;
                }
                control.wait_for_change().await;
            }
        }
    }
}

fn compute_percent_0_99(downloaded: u64, total: Option<u64>) -> Option<u8> {
    let t = total?;
    if t == 0 {
        return Some(0);
    }
    let p = (downloaded.saturating_mul(99)).saturating_div(t);
    Some(p.min(99) as u8)
}

/// Format of a downloaded artifact, derived from the final destination name.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
enum DownloadedFormat {
    Zip,
    TarGz,
    Other,
}

fn downloaded_format(dest: &Path) -> DownloadedFormat {
    let name = dest
        .file_name()
        .and_then(|name| name.to_str())
        .unwrap_or_default()
        .to_ascii_lowercase();

    if name.ends_with(".zip") {
        DownloadedFormat::Zip
    } else if name.ends_with(".tar.gz") || name.ends_with(".tgz") {
        DownloadedFormat::TarGz
    } else {
        DownloadedFormat::Other
    }
}

/// Expected integrity of a downloaded file, from the publisher's metadata.
///
/// Both checks are optional; a download without published metadata keeps the
/// existing byte-count and archive-structure validation only.
#[derive(Debug, Clone, Default)]
pub struct ExpectedIntegrity {
    /// Published byte size of the artifact.
    pub size: Option<u64>,
    /// Published SHA-256 digest (hex, case-insensitive).
    pub sha256: Option<String>,
}

/// Parse a sha256sum-style checksum file (`<hex>  <name>` lines).
///
/// Returns `(digest, file name)` pairs; malformed lines are skipped. Binary
/// mode markers (`*name`) and surrounding whitespace are normalized.
pub(crate) fn parse_sha256_sums(content: &str) -> Vec<(String, String)> {
    let mut sums = Vec::new();

    for line in content.lines() {
        let line = line.trim();
        if line.is_empty() {
            continue;
        }
        let Some((digest, name)) = line.split_once(char::is_whitespace) else {
            continue;
        };
        let digest = digest.trim().to_ascii_lowercase();
        let name = name.trim().trim_start_matches('*').trim();
        if digest.len() == 64 && digest.chars().all(|c| c.is_ascii_hexdigit()) && !name.is_empty() {
            sums.push((digest, name.to_string()));
        }
    }

    sums
}

/// Look up the published SHA-256 digest for `file_name` in a checksum file.
pub(crate) fn sha256_from_sums(content: &str, file_name: &str) -> Option<String> {
    parse_sha256_sums(content)
        .into_iter()
        .find(|(_, name)| name == file_name)
        .map(|(digest, _)| digest)
}

/// Fetch a checksum file, trying each URL in order.
///
/// Checksum files are small, so the first successful response wins. Returns
/// `None` (after logging) when every source fails: a mirror that does not
/// host the checksum file must not break the download itself.
async fn fetch_checksum_text(client: &Client, urls: &[String]) -> Option<String> {
    for url in urls {
        match send_get(client, url, false).await {
            Ok(resp) if resp.status().is_success() => match resp.text().await {
                Ok(text) => return Some(text),
                Err(error) => {
                    log::warn!(
                        "Failed to read checksum file from {}: {}",
                        log_redact::url_for_log(url),
                        log_redact::redact_text(&error.to_string())
                    );
                }
            },
            Ok(resp) => {
                log::warn!(
                    "Checksum file request to {} returned {}",
                    log_redact::url_for_log(url),
                    resp.status()
                );
            }
            Err(error) => {
                log::warn!(
                    "Failed to fetch checksum file from {}: {}",
                    log_redact::url_for_log(url),
                    log_redact::redact_text(&error.to_string())
                );
            }
        }
    }

    None
}

/// Resolve the published SHA-256 digest for `file_name`.
///
/// Returns `None` (with a warning) when the checksum file or the entry is
/// unavailable, so callers fall back to size and structure validation.
pub(crate) async fn resolve_expected_sha256(
    client: &Client,
    checksum_urls: &[String],
    file_name: &str,
) -> Option<String> {
    if checksum_urls.is_empty() {
        return None;
    }

    let Some(content) = fetch_checksum_text(client, checksum_urls).await else {
        log::warn!(
            "Checksum file for {} is unavailable; continuing with size and structure checks only",
            file_name
        );
        return None;
    };

    let digest = sha256_from_sums(&content, file_name);
    if digest.is_none() {
        log::warn!(
            "Checksum file has no entry for {}; continuing with size and structure checks only",
            file_name
        );
    }
    digest
}

/// Streamed SHA-256 of a file. Blocking; call from a blocking thread.
fn sha256_file_hex(path: &Path) -> Result<String> {
    let mut file = fs::File::open(path).map_err(|e| AppError::io(e.to_string()))?;
    let mut hasher = sha2::Sha256::new();
    let mut buffer = vec![0u8; 64 * 1024];

    loop {
        let read = file
            .read(&mut buffer)
            .map_err(|e| AppError::io(e.to_string()))?;
        if read == 0 {
            break;
        }
        hasher.update(&buffer[..read]);
    }

    let digest = hasher.finalize();
    let mut hex = String::with_capacity(digest.len() * 2);
    for byte in digest {
        use std::fmt::Write as _;
        let _ = write!(hex, "{byte:02x}");
    }
    Ok(hex)
}

/// Verify a downloaded file against its published size and checksum.
fn verify_expected_integrity(
    path: &Path,
    written: u64,
    integrity: &ExpectedIntegrity,
) -> Result<()> {
    if let Some(expected) = integrity.size {
        if expected != written {
            return Err(AppError::download_integrity(
                "size",
                &format!("{expected} bytes"),
                &format!("{written} bytes"),
            ));
        }
    }

    if let Some(expected) = &integrity.sha256 {
        let actual = sha256_file_hex(path)?;
        if !actual.eq_ignore_ascii_case(expected) {
            return Err(AppError::download_integrity("sha256", expected, &actual));
        }
    }

    Ok(())
}

/// Validate a completed download before it is allowed to replace the old file.
fn validate_downloaded_artifact(
    temp_path: &Path,
    dest: &Path,
    expected_total: Option<u64>,
    written: u64,
    integrity: Option<&ExpectedIntegrity>,
) -> Result<()> {
    fs_ops::validate_file_length(temp_path, expected_total, written)?;

    if let Some(integrity) = integrity {
        verify_expected_integrity(temp_path, written, integrity)?;
    }

    match downloaded_format(dest) {
        DownloadedFormat::Zip => validate_zip_archive(temp_path).map_err(|e| {
            AppError::network(current_locale().download_invalid_zip(&e.to_string()))
        })?,
        DownloadedFormat::TarGz => validate_tar_gz_archive(temp_path).map_err(|e| {
            AppError::network(current_locale().download_invalid_tar_gz(&e.to_string()))
        })?,
        DownloadedFormat::Other => {}
    }

    Ok(())
}

/// Validate the temporary download and atomically move it into place.
///
/// Only the temporary file is removed when validation or replacement fails, so
/// a previous artifact at `dest` survives a failed download.
fn finalize_downloaded_file(
    temp_path: &Path,
    dest: &Path,
    expected_total: Option<u64>,
    written: u64,
    integrity: Option<&ExpectedIntegrity>,
) -> Result<()> {
    let result = validate_downloaded_artifact(temp_path, dest, expected_total, written, integrity)
        .and_then(|()| fs_ops::replace_file_atomically(temp_path, dest));

    if result.is_err() {
        let _ = fs::remove_file(temp_path);
    }

    result
}

struct DownloadOutcome {
    downloaded: u64,
    total: Option<u64>,
}

async fn finalize_download_async(
    temp_path: PathBuf,
    dest: PathBuf,
    outcome: DownloadOutcome,
    integrity: Option<ExpectedIntegrity>,
) -> Result<()> {
    let cleanup_path = temp_path.clone();
    let result = tokio::task::spawn_blocking(move || {
        finalize_downloaded_file(
            &temp_path,
            &dest,
            outcome.total,
            outcome.downloaded,
            integrity.as_ref(),
        )
    })
    .await;

    match result {
        Ok(inner) => inner,
        Err(error) => {
            let _ = fs::remove_file(&cleanup_path);
            Err(AppError::network(
                current_locale().download_verify_task_failed(&error.to_string()),
            ))
        }
    }
}

/// Download a file from `url` and atomically replace `dest`.
///
/// The stream is written to a unique temporary sibling first. Only after the
/// byte count, the published size and checksum carried by `integrity` (when
/// available), and the archive structure are verified is the temporary file
/// moved over `dest`. On failure the temporary file is removed and the
/// previous file is left untouched.
pub(crate) async fn download_file_verified(
    client: &Client,
    url: &str,
    dest: &Path,
    integrity: Option<&ExpectedIntegrity>,
    opts: Option<&DownloadOptions<'_>>,
) -> Result<()> {
    log::debug!(
        "Downloading {} -> {}",
        log_redact::url_for_log(url),
        log_redact::path_name(dest)
    );
    if let Some(parent) = dest.parent() {
        fs::create_dir_all(parent).map_err(|e| AppError::io(e.to_string()))?;
    }

    let (temp_path, file) = fs_ops::create_unique_sibling_file(dest, "part")?;

    let outcome = match download_file_inner(client, url, file, opts).await {
        Ok(outcome) => outcome,
        Err(error) => {
            let _ = fs::remove_file(&temp_path);
            return Err(error);
        }
    };

    finalize_download_async(temp_path, dest.to_path_buf(), outcome, integrity.cloned()).await
}

/// Attempts per URL before moving to the next fallback.
const DOWNLOAD_ATTEMPTS_PER_URL: usize = 2;
/// Pause between attempts on the same URL.
const DOWNLOAD_RETRY_BACKOFF: Duration = Duration::from_millis(750);

pub(crate) async fn download_file_with_fallbacks(
    client: &Client,
    urls: &[String],
    dest: &Path,
    integrity: Option<&ExpectedIntegrity>,
    opts: Option<&DownloadOptions<'_>>,
) -> Result<()> {
    let mut last_error = None;

    for (index, url) in urls.iter().enumerate() {
        if index > 0 {
            log::warn!(
                "Retrying download with fallback URL: {}",
                log_redact::url_for_log(url)
            );
            if let Some(o) = opts {
                emit_download_progress(
                    o,
                    0,
                    None,
                    None,
                    None,
                    "downloading",
                    DownloadMessage::AccelerationFallback,
                )?;
            }
        }

        for attempt in 1..=DOWNLOAD_ATTEMPTS_PER_URL {
            match download_file_verified(client, url, dest, integrity, opts).await {
                Ok(()) => return Ok(()),
                Err(error) if error.kind() == ErrorKind::DownloadCancelled => return Err(error),
                Err(error) => {
                    log::warn!(
                        "Download failed for {} (attempt {}/{}): {}",
                        log_redact::url_for_log(url),
                        attempt,
                        DOWNLOAD_ATTEMPTS_PER_URL,
                        log_redact::redact_text(&error.to_string())
                    );
                    let integrity_failed = error.is_download_integrity();
                    last_error = Some(error);
                    // A failed integrity check means the source served wrong
                    // content; retrying the same URL cannot fix that.
                    if integrity_failed {
                        break;
                    }
                    if attempt < DOWNLOAD_ATTEMPTS_PER_URL {
                        tokio::time::sleep(DOWNLOAD_RETRY_BACKOFF).await;
                    }
                }
            }
        }
    }

    Err(last_error.unwrap_or_else(|| AppError::network(current_locale().download_no_urls())))
}

async fn download_file_inner(
    client: &Client,
    url: &str,
    mut file: fs::File,
    opts: Option<&DownloadOptions<'_>>,
) -> Result<DownloadOutcome> {
    let resp = send_get(client, url, false)
        .await
        .map_err(|e| AppError::network(e.to_string()))?;
    ensure_success_status(&resp, AppError::network)?;

    let total = resp.content_length();
    let mut downloaded: u64 = 0;
    let mut last_emit = Instant::now();
    let mut last_percent: u8 = 0;
    let mut meter = SpeedMeter::new();

    if let Some(o) = opts {
        emit_download_progress(
            o,
            0,
            total,
            compute_percent_0_99(0, total),
            None,
            "downloading",
            DownloadMessage::Starting,
        )?;
    }

    let mut stream = resp.bytes_stream();

    loop {
        if let Some(o) = opts {
            if let Some(control) = o.control {
                checkpoint(control, o, downloaded, total).await?;
            }
        }

        let next = match opts.and_then(|o| o.control) {
            Some(control) => tokio::select! {
                item = stream.next() => item,
                _ = control.wait_for_change() => continue,
            },
            None => stream.next().await,
        };

        let Some(chunk) = next else {
            break;
        };
        let chunk = chunk.map_err(|e| AppError::network(e.to_string()))?;
        file.write_all(&chunk)
            .map_err(|e| AppError::io(e.to_string()))?;

        downloaded += chunk.len() as u64;

        if let Some(o) = opts {
            let now = Instant::now();
            let current_percent = compute_percent_0_99(downloaded, total).unwrap_or(0);
            if now.duration_since(last_emit) >= Duration::from_millis(100)
                || current_percent > last_percent
            {
                emit_download_progress(
                    o,
                    downloaded,
                    total,
                    compute_percent_0_99(downloaded, total),
                    meter.update(downloaded, now),
                    "downloading",
                    DownloadMessage::Downloading,
                )?;
                last_emit = now;
                last_percent = current_percent;
            }
        }
    }

    file.flush().map_err(|e| AppError::io(e.to_string()))?;

    if let Some(o) = opts {
        // Keep 100 reserved for the terminal "done" event.
        emit_download_progress(
            o,
            downloaded,
            total,
            compute_percent_0_99(downloaded, total).or(Some(99)),
            meter.update(downloaded, Instant::now()),
            "downloading",
            DownloadMessage::Completed,
        )?;
    }

    Ok(DownloadOutcome { downloaded, total })
}

/// Download and register an AstrBot version archive.
pub async fn download_version(
    client: &Client,
    release: &GitHubRelease,
    app_handle: Option<&AppHandle>,
    task_id: Option<&str>,
) -> Result<()> {
    let version = &release.tag_name;
    log::info!("Downloading version {}", version);
    // Register before touching the target file so a duplicate install cannot
    // delete the archive that the active download is writing.
    let guard = download_control::acquire(version)?;
    let versions_dir = get_versions_dir();
    let zip_path = resolve_version_zip_path(version)?;

    std::fs::create_dir_all(&versions_dir)
        .map_err(|e| AppError::io(format!("Failed to create versions dir: {}", e)))?;

    // The existing archive is deliberately kept until a verified download
    // atomically replaces it, so a failed download cannot remove a usable zip.
    let opts = app_handle.map(|ah| DownloadOptions {
        app_handle: ah,
        id: version,
        control: Some(guard.control()),
        task_id,
    });

    let core_archive_urls = get_source_archive_urls(version);
    // GitHub does not publish a size or checksum for auto-generated source
    // archives, so validation relies on byte count and archive structure.
    download_file_with_fallbacks(client, &core_archive_urls, &zip_path, None, opts.as_ref())
        .await?;

    if let Some(o) = &opts {
        let size = std::fs::metadata(&zip_path).map(|m| m.len()).ok();
        emit_download_progress(
            o,
            size.unwrap_or(0),
            size,
            Some(100),
            None,
            "done",
            DownloadMessage::Completed,
        )?;
    }

    let zip_path_str = zip_path
        .to_str()
        .ok_or_else(|| {
            AppError::io(format!(
                "Version zip path is not valid UTF-8: {}",
                log_redact::path_name(&zip_path)
            ))
        })?
        .to_string();

    let installed = InstalledVersion {
        version: version.to_string(),
        zip_path: zip_path_str,
    };

    let version_owned = version.to_string();
    with_manifest_mut(move |manifest| {
        manifest
            .installed_versions
            .retain(|v| v.version != version_owned.as_str());
        manifest.installed_versions.push(installed);
        Ok(())
    })?;

    Ok(())
}

/// Unregister and remove an AstrBot version archive.
pub fn remove_version(version: &str) -> Result<()> {
    log::info!("Removing version {}", version);
    let zip_path = resolve_version_zip_path(version)?;

    // Removing the archive of a version whose download is still in flight
    // would be silently undone when the download finishes and re-registers
    // the same zip.
    if download_control::is_active(version) {
        return Err(AppError::other(
            current_locale().version_remove_download_active(),
        ));
    }

    let version_owned = version.to_string();
    with_manifest_mut(|manifest| {
        for inst in manifest.instances.values() {
            if inst.version == version_owned.as_str() {
                return Err(AppError::version_in_use(&version_owned, &inst.name));
            }
        }

        manifest
            .installed_versions
            .retain(|v| v.version != version_owned.as_str());
        Ok(())
    })?;

    if zip_path.exists() {
        // The version is already unregistered; a leftover archive must
        // surface instead of silently occupying disk space.
        if let Err(e) = std::fs::remove_file(&zip_path) {
            return Err(AppError::io(format!(
                "Failed to remove the version archive {}: {e}",
                log_redact::path_name(&zip_path)
            )));
        }
    }

    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    fn meter_at(base: Instant) -> SpeedMeter {
        SpeedMeter {
            last_bytes: 0,
            last_at: base,
            smoothed: 0.0,
        }
    }

    #[test]
    fn speed_meter_smooths_samples() {
        let base = Instant::now();
        let mut meter = meter_at(base);

        assert_eq!(
            meter.update(1_000_000, base + Duration::from_secs(1)),
            Some(1_000_000)
        );
        assert_eq!(
            meter.update(3_000_000, base + Duration::from_secs(2)),
            Some(1_400_000)
        );
    }

    #[test]
    fn speed_meter_ignores_short_windows() {
        let base = Instant::now();
        let mut meter = meter_at(base);

        assert_eq!(meter.update(100, base + Duration::from_millis(10)), None);
        assert_eq!(
            meter.update(1_000_000, base + Duration::from_secs(1)),
            Some(1_000_000)
        );
    }

    #[test]
    fn percent_reserves_hundred_for_terminal_event() {
        assert_eq!(compute_percent_0_99(0, None), None);
        assert_eq!(compute_percent_0_99(0, Some(100)), Some(0));
        assert_eq!(compute_percent_0_99(50, Some(100)), Some(49));
        assert_eq!(compute_percent_0_99(100, Some(100)), Some(99));
    }

    struct TestDir(PathBuf);

    impl TestDir {
        fn new(label: &str) -> Result<Self> {
            let path = std::env::temp_dir().join(format!(
                "astrbot-launcher-download-{}-{}",
                label,
                uuid::Uuid::new_v4()
            ));
            fs::create_dir_all(&path)?;
            Ok(Self(path))
        }

        fn path(&self) -> &Path {
            &self.0
        }
    }

    impl Drop for TestDir {
        fn drop(&mut self) {
            let _ = fs::remove_dir_all(&self.0);
        }
    }

    fn write_file(path: &Path, content: &[u8]) -> Result<()> {
        let mut file = fs::File::create(path)?;
        file.write_all(content)?;
        Ok(())
    }

    fn write_zip(path: &Path) -> Result<()> {
        let file = fs::File::create(path)?;
        let mut writer = zip::ZipWriter::new(file);
        let options = zip::write::SimpleFileOptions::default();
        writer.start_file("data/config.json", options)?;
        writer.write_all(b"{}")?;
        let file = writer.finish()?;
        file.sync_all()?;
        Ok(())
    }

    #[test]
    fn artifact_format_is_detected_from_destination() {
        assert_eq!(
            downloaded_format(Path::new("artifact.zip")),
            DownloadedFormat::Zip
        );
        assert_eq!(
            downloaded_format(Path::new("artifact.ZIP")),
            DownloadedFormat::Zip
        );
        assert_eq!(
            downloaded_format(Path::new("artifact.tar.gz")),
            DownloadedFormat::TarGz
        );
        assert_eq!(
            downloaded_format(Path::new("artifact.tgz")),
            DownloadedFormat::TarGz
        );
        assert_eq!(
            downloaded_format(Path::new("artifact.exe")),
            DownloadedFormat::Other
        );
    }

    #[test]
    fn length_mismatch_keeps_existing_destination() -> Result<()> {
        let dir = TestDir::new("length")?;
        let dest = dir.path().join("artifact.bin");
        let temp = dir.path().join(".artifact.bin.part-test");
        write_file(&dest, b"old")?;
        write_file(&temp, b"abc")?;

        assert!(finalize_downloaded_file(&temp, &dest, Some(5), 3, None).is_err());

        assert_eq!(fs::read(&dest)?, b"old");
        assert!(!temp.exists());
        Ok(())
    }

    #[test]
    fn invalid_zip_keeps_existing_destination() -> Result<()> {
        let dir = TestDir::new("invalid-zip")?;
        let dest = dir.path().join("artifact.zip");
        let temp = dir.path().join(".artifact.zip.part-test");
        let payload = b"not a zip";
        write_file(&dest, b"old")?;
        write_file(&temp, payload)?;
        let len = payload.len() as u64;

        assert!(finalize_downloaded_file(&temp, &dest, Some(len), len, None).is_err());

        assert_eq!(fs::read(&dest)?, b"old");
        assert!(!temp.exists());
        Ok(())
    }

    #[test]
    fn valid_zip_replaces_existing_destination() -> Result<()> {
        let dir = TestDir::new("valid-zip")?;
        let dest = dir.path().join("artifact.zip");
        let temp = dir.path().join(".artifact.zip.part-test");
        write_file(&dest, b"old")?;
        write_zip(&temp)?;
        let len = fs::metadata(&temp)?.len();

        finalize_downloaded_file(&temp, &dest, Some(len), len, None)?;

        validate_zip_archive(&dest)?;
        assert!(!temp.exists());
        Ok(())
    }

    #[test]
    fn sha256_sums_parse_standard_and_binary_markers() {
        let content = "\
9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08  node-v22.10.0-win-x64.zip
2c26b46b68ffc68ff99b453c1d30413413422d706483bfa0f98a5e886266e7ae *uv-x86_64-pc-windows-msvc.zip
not-a-digest  broken-entry
abc123  too-short

";
        let sums = parse_sha256_sums(content);

        assert_eq!(sums.len(), 2);
        assert_eq!(
            sha256_from_sums(content, "node-v22.10.0-win-x64.zip").as_deref(),
            Some("9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08")
        );
        assert_eq!(
            sha256_from_sums(content, "uv-x86_64-pc-windows-msvc.zip").as_deref(),
            Some("2c26b46b68ffc68ff99b453c1d30413413422d706483bfa0f98a5e886266e7ae")
        );
        assert_eq!(sha256_from_sums(content, "missing.zip"), None);
    }

    #[test]
    fn size_mismatch_is_an_integrity_error_and_keeps_destination() -> Result<()> {
        let dir = TestDir::new("size-integrity")?;
        let dest = dir.path().join("artifact.bin");
        let temp = dir.path().join(".artifact.bin.part-test");
        write_file(&dest, b"old")?;
        write_file(&temp, b"abc")?;

        let integrity = ExpectedIntegrity {
            size: Some(5),
            sha256: None,
        };
        let result = finalize_downloaded_file(&temp, &dest, None, 3, Some(&integrity));

        let error = result.err().unwrap_or_else(|| AppError::other("must fail"));
        assert!(error.is_download_integrity());
        assert_eq!(fs::read(&dest)?, b"old");
        assert!(!temp.exists());
        Ok(())
    }

    #[test]
    fn sha256_mismatch_is_an_integrity_error_and_keeps_destination() -> Result<()> {
        let dir = TestDir::new("sha-integrity")?;
        let dest = dir.path().join("artifact.bin");
        let temp = dir.path().join(".artifact.bin.part-test");
        write_file(&dest, b"old")?;
        write_file(&temp, b"abc")?;

        let integrity = ExpectedIntegrity {
            size: None,
            sha256: Some(
                "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08".to_string(),
            ),
        };
        let result = finalize_downloaded_file(&temp, &dest, None, 3, Some(&integrity));

        let error = result.err().unwrap_or_else(|| AppError::other("must fail"));
        assert!(error.is_download_integrity());
        assert_eq!(fs::read(&dest)?, b"old");
        assert!(!temp.exists());
        Ok(())
    }

    #[test]
    fn matching_integrity_replaces_destination() -> Result<()> {
        let dir = TestDir::new("integrity-match")?;
        let dest = dir.path().join("artifact.bin");
        let temp = dir.path().join(".artifact.bin.part-test");
        write_file(&dest, b"old")?;
        write_file(&temp, b"abc")?;

        let integrity = ExpectedIntegrity {
            size: Some(3),
            // SHA-256 of "abc".
            sha256: Some(
                "BA7816BF8F01CFEA414140DE5DAE2223B00361A396177A9CB410FF61F20015AD".to_string(),
            ),
        };
        finalize_downloaded_file(&temp, &dest, None, 3, Some(&integrity))?;

        assert_eq!(fs::read(&dest)?, b"abc");
        assert!(!temp.exists());
        Ok(())
    }
}
