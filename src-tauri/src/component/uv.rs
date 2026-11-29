use std::path::PathBuf;
use std::time::Duration;

use reqwest::Client;
use tauri::AppHandle;
use tokio::process::Command;

use super::common::install_from_archive_with_progress;
use super::types::{result_keys, ComponentActionResult};
use super::version;
use crate::archive::ArchiveFormat;
use crate::config::{load_config, AppConfig};
use crate::error::{AppError, Result};
use crate::github::GitHubRelease;
use crate::i18n::current_locale;
use crate::network_config;
use crate::platform::get_uv_archive_name;
use crate::utils::index_url::wrap_with_proxy;
use crate::utils::log_redact;
use crate::utils::net::fetch_json;
use crate::utils::paths::{get_component_dir, get_uv_cache_dir, get_uv_exe_path, get_uvx_exe_path};

const UV_LATEST_RELEASE_API: &str = "https://api.github.com/repos/astral-sh/uv/releases/latest";

/// Same deadline as the cached `version::probe_exe_version`; a hung
/// `uv --version` must not block the install flow forever.
const VERSION_PROBE_TIMEOUT: Duration = Duration::from_secs(3);

pub fn is_uv_installed() -> bool {
    let uv_dir = get_component_dir("uv");
    let uv_exe = get_uv_exe_path(&uv_dir);
    let uvx_exe = get_uvx_exe_path(&uv_dir);
    uv_exe.exists() && uvx_exe.exists()
}

/// Detect the installed uv version by running its executable.
pub fn detect_uv_version() -> Option<String> {
    let exe = get_uv_exe_path(&get_component_dir("uv"));
    let raw = version::probe_exe_version(&exe)?;
    version::parse_version_output(&raw, "uv ")
}

/// Parse a uv release tag (e.g. `0.9.5`, occasionally `v0.9.5`) into a clean
/// version string. Returns `None` for tags that are not semantic versions.
fn parse_uv_release_tag(tag: &str) -> Option<String> {
    let trimmed = tag.trim();
    let version = trimmed
        .strip_prefix('v')
        .or_else(|| trimmed.strip_prefix('V'))
        .unwrap_or(trimmed);
    semver::Version::parse(version).ok()?;
    Some(version.to_string())
}

/// Resolve the latest uv version from the GitHub latest-release API, honoring
/// the configured GitHub proxy. Mirrors only affect downloads, so the version
/// always comes from the release metadata.
pub(super) async fn fetch_latest_uv_version(client: &Client) -> Result<String> {
    let config = load_config()?;
    let url = wrap_with_proxy(&config.github_proxy, UV_LATEST_RELEASE_API);
    let release: GitHubRelease = fetch_json(client, &url).await?;
    parse_uv_release_tag(&release.tag_name).ok_or_else(|| {
        AppError::network(format!(
            "Unexpected uv release tag from GitHub: {}",
            release.tag_name
        ))
    })
}

pub fn get_uv_executable() -> Result<PathBuf> {
    let uv_dir = get_component_dir("uv");
    let uv_exe = get_uv_exe_path(&uv_dir);
    if uv_exe.exists() {
        Ok(uv_exe)
    } else {
        Err(AppError::other(current_locale().uv_not_installed()))
    }
}

pub async fn clear_uv_cache() -> Result<()> {
    if !is_uv_installed() {
        return Err(AppError::other(current_locale().uv_not_installed()));
    }

    let mut cmd = Command::new(get_uv_executable()?);
    cmd.arg("cache")
        .arg("clean")
        .arg("--cache-dir")
        .arg(get_uv_cache_dir());

    #[cfg(target_os = "windows")]
    {
        use windows::Win32::System::Threading::CREATE_NO_WINDOW;
        cmd.creation_flags(CREATE_NO_WINDOW.0);
    }

    let output = cmd
        .output()
        .await
        .map_err(|e| AppError::io(current_locale().uv_cache_run_failed(&e.to_string())))?;
    if !output.status.success() {
        return Err(AppError::io(current_locale().uv_cache_clean_failed(
            &output.status.to_string(),
            &log_redact::redact_text(String::from_utf8_lossy(&output.stderr).trim()),
        )));
    }

    log::info!("uv cache cleared");
    Ok(())
}

pub async fn uv_sync(
    venv_python: &std::path::Path,
    venv_dir: &std::path::Path,
    core_dir: &std::path::Path,
    config: &AppConfig,
) -> Result<()> {
    let uv_exe = get_uv_executable()?;

    let cache_dir = get_uv_cache_dir();
    std::fs::create_dir_all(&cache_dir)
        .map_err(|e| AppError::io(format!("Failed to create uv cache dir: {}", e)))?;

    let default_index = network_config::default_index(config);
    let new_path = crate::component::build_instance_path(venv_python, config.ignore_external_path)?;
    let proxy_env_vars = match network_config::proxy_env_vars(config) {
        Ok(vars) => vars,
        Err(e) => {
            log::warn!(
                "Failed to prepare proxy env for uv sync, fallback to no proxy: {}",
                log_redact::redact_text(&e.to_string())
            );
            Vec::new()
        }
    };

    let mut cmd = Command::new(&uv_exe);
    cmd.arg("sync")
        .arg("--active")
        .arg("--no-managed-python")
        .arg("--no-python-downloads")
        .arg("--inexact")
        .arg("--python")
        .arg(venv_python)
        .arg("--cache-dir")
        .arg(&cache_dir)
        .arg("--default-index")
        .arg(default_index)
        .current_dir(core_dir)
        .env("PATH", new_path)
        .env("VIRTUAL_ENV", venv_dir)
        .env_remove("PYTHONHOME");
    crate::utils::proxy::apply_proxy_env(&mut cmd, &proxy_env_vars);

    #[cfg(target_os = "windows")]
    {
        use windows::Win32::System::Threading::CREATE_NO_WINDOW;
        cmd.creation_flags(CREATE_NO_WINDOW.0);
    }

    let output = cmd
        .output()
        .await
        .map_err(|e| AppError::python(format!("Failed to run uv sync: {}", e)))?;

    if !output.status.success() {
        let stderr = String::from_utf8_lossy(&output.stderr);
        return Err(AppError::python(format!(
            "uv sync failed: {}",
            log_redact::redact_text(&stderr)
        )));
    }

    Ok(())
}

pub async fn install_uv(
    client: &Client,
    app_handle: Option<&AppHandle>,
) -> Result<ComponentActionResult> {
    if is_uv_installed() {
        return Ok(ComponentActionResult::new(
            result_keys::ALREADY_INSTALLED,
            "uv 已安装",
        ));
    }
    let version = do_install_uv(client, app_handle).await?;
    let message = format!("已安装 uv：{}", version);
    Ok(ComponentActionResult::with_versions(
        result_keys::INSTALLED,
        vec![version],
        message,
    ))
}

/// Uninstall uv.
pub fn uninstall_uv() -> Result<ComponentActionResult> {
    let dir = get_component_dir("uv");
    if dir.exists() {
        std::fs::remove_dir_all(&dir)
            .map_err(|e| AppError::io(format!("Failed to remove uv: {}", e)))?;
        Ok(ComponentActionResult::new(
            result_keys::UNINSTALLED,
            "已卸载 uv",
        ))
    } else {
        Ok(ComponentActionResult::new(
            result_keys::NOT_INSTALLED,
            "uv 组件未安装",
        ))
    }
}

pub async fn reinstall_uv(
    client: &Client,
    app_handle: Option<&AppHandle>,
) -> Result<ComponentActionResult> {
    let version = do_install_uv(client, app_handle).await?;
    let message = format!("已重新安装 uv：{}", version);
    Ok(ComponentActionResult::with_versions(
        result_keys::REINSTALLED,
        vec![version],
        message,
    ))
}

async fn detect_installed_uv_version(uv_exe: &std::path::Path) -> String {
    let mut cmd = Command::new(uv_exe);
    cmd.arg("--version").kill_on_drop(true);

    #[cfg(target_os = "windows")]
    {
        use windows::Win32::System::Threading::CREATE_NO_WINDOW;
        cmd.creation_flags(CREATE_NO_WINDOW.0);
    }

    // Bounded like `detect_uv_version`; without a deadline a hung probe
    // would block the install flow forever on this cosmetic version read.
    match tokio::time::timeout(VERSION_PROBE_TIMEOUT, cmd.output()).await {
        Ok(Ok(output)) if output.status.success() => {
            let stdout = String::from_utf8_lossy(&output.stdout);
            version::parse_version_output(&stdout, "uv ").unwrap_or_else(|| "latest".to_string())
        }
        Ok(Ok(output)) => {
            log::warn!(
                "Failed to detect installed uv version, exit status: {}",
                output.status
            );
            "latest".to_string()
        }
        Ok(Err(e)) => {
            log::warn!("Failed to run uv --version after install: {}", e);
            "latest".to_string()
        }
        Err(_) => {
            log::warn!("Timed out running uv --version after install");
            "latest".to_string()
        }
    }
}

async fn do_install_uv(client: &Client, app_handle: Option<&AppHandle>) -> Result<String> {
    let target_dir = get_component_dir("uv");

    let archive_name =
        get_uv_archive_name().map_err(|e| AppError::io(format!("Unsupported platform: {}", e)))?;
    let (urls, checksum_urls) = match load_config() {
        Ok(config) => (
            network_config::uv_download_urls(config.as_ref(), archive_name),
            network_config::uv_checksum_urls(config.as_ref()),
        ),
        Err(_) => (
            vec![format!(
                "https://github.com/astral-sh/uv/releases/latest/download/{}",
                archive_name
            )],
            vec!["https://github.com/astral-sh/uv/releases/latest/download/sha256.sum".to_string()],
        ),
    };
    let archive = super::common::ComponentArchive {
        urls,
        file_name: archive_name.to_string(),
        checksum_urls,
    };

    let archive_path = target_dir.join(archive_name);
    let archive_format = if archive_name.ends_with(".zip") {
        ArchiveFormat::Zip
    } else {
        ArchiveFormat::TarGz
    };
    install_from_archive_with_progress(
        client,
        &archive,
        &target_dir,
        &archive_path,
        archive_format,
        "uv",
        app_handle,
    )
    .await?;

    let uv_exe = get_uv_exe_path(&target_dir);
    if !uv_exe.exists() {
        return Err(AppError::io(format!(
            "uv extracted but executable not found: {}",
            log_redact::path_name(&uv_exe)
        )));
    }

    let uvx_exe = get_uvx_exe_path(&target_dir);
    if !uvx_exe.exists() {
        return Err(AppError::io(format!(
            "uv extracted but uvx executable not found: {}",
            log_redact::path_name(&uvx_exe)
        )));
    }

    Ok(detect_installed_uv_version(&uv_exe).await)
}

#[cfg(test)]
mod tests {
    use super::{parse_uv_release_tag, GitHubRelease};
    use crate::error::Result;

    #[test]
    fn latest_release_payload_yields_a_clean_version() -> Result<()> {
        // Mirrors the GitHub `releases/latest` payload shape (extra fields are
        // ignored by serde).
        let release: GitHubRelease = serde_json::from_str(
            r#"{
                "tag_name": "0.9.5",
                "name": "0.9.5",
                "published_at": "2026-11-20T00:00:00Z",
                "prerelease": false,
                "assets": [],
                "html_url": "https://github.com/astral-sh/uv/releases/tag/0.9.5",
                "body": null
            }"#,
        )?;

        assert_eq!(
            parse_uv_release_tag(&release.tag_name).as_deref(),
            Some("0.9.5")
        );
        Ok(())
    }

    #[test]
    fn release_tag_parsing_tolerates_a_v_prefix_and_rejects_garbage() {
        assert_eq!(parse_uv_release_tag("v0.9.5").as_deref(), Some("0.9.5"));
        assert_eq!(parse_uv_release_tag(" 0.9.5 ").as_deref(), Some("0.9.5"));
        assert_eq!(parse_uv_release_tag("latest"), None);
        assert_eq!(parse_uv_release_tag(""), None);
    }
}
