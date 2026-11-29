use std::path::{Path, PathBuf};

use reqwest::Client;
use tauri::AppHandle;
use tokio::process::Command;

use super::common::install_from_archive_with_progress;
use super::types::{result_keys, ComponentActionResult};
use crate::archive::ArchiveFormat;
use crate::config::{load_config, AppConfig};
use crate::error::{AppError, Result};
use crate::github::{fetch_python_releases, GitHubAsset, GitHubRelease};
use crate::network_config;
use crate::platform::get_python310_asset;
use crate::utils::log_redact;
use crate::utils::net::{ensure_success_status, send_get};
use crate::utils::paths::{get_python_exe_path, get_python_runtime_dir, get_venv_python};

const RUNTIME_PY310: &str = "py310";
pub(super) const RUNTIME_PY312: &str = "py312";

/// (runtime dir id, display label) for the managed runtimes, in install order.
pub(super) const RUNTIME_VERSIONS: [(&str, &str); 2] = [
    (RUNTIME_PY310, "Python 3.10"),
    (RUNTIME_PY312, "Python 3.12"),
];

/// Check whether the unified python component is installed.
/// Python is considered installed only when both 3.10 and 3.12 runtimes exist.
pub(super) fn is_component_installed() -> bool {
    is_runtime_installed(RUNTIME_PY310) && is_runtime_installed(RUNTIME_PY312)
}

/// Detect the installed version of one runtime by running its executable.
pub(super) fn runtime_version(runtime: &str) -> Option<String> {
    let exe = get_python_exe_path(&get_python_runtime_dir(runtime));
    let raw = super::version::probe_exe_version(&exe)?;
    super::version::parse_version_output(&raw, "Python ")
}

/// Determine whether a given AstrBot version requires Python 3.10.
/// v4.14.6 and earlier -> 3.10, v4.14.7+ -> 3.12.
fn requires_python310(version: &str) -> bool {
    let version = version.strip_prefix('v').unwrap_or(version);
    let parts: Vec<u32> = version.split('.').filter_map(|s| s.parse().ok()).collect();

    match parts.as_slice() {
        [major, minor, patch, ..] => (*major, *minor, *patch) <= (4, 14, 6),
        [major, minor] => (*major, *minor) <= (4, 14),
        [major] => *major <= 4,
        _ => false,
    }
}

/// Get the appropriate Python executable for a given AstrBot version.
pub fn get_python_for_version(version: &str) -> Result<PathBuf> {
    let runtime = if requires_python310(version) {
        RUNTIME_PY310
    } else {
        RUNTIME_PY312
    };

    let dir = get_python_runtime_dir(runtime);
    let exe = get_python_exe_path(&dir);
    if exe.exists() {
        Ok(exe)
    } else {
        Err(AppError::python_not_installed())
    }
}

/// Install unified Python component (3.10 + 3.12).
pub(super) async fn install_component(
    client: &Client,
    app_handle: Option<&AppHandle>,
) -> Result<ComponentActionResult> {
    if is_component_installed() {
        return Ok(ComponentActionResult::new(
            result_keys::ALREADY_INSTALLED,
            "Python 已安装",
        ));
    }
    let installed = install_missing_runtimes(client, app_handle).await?;
    if installed.is_empty() {
        Ok(ComponentActionResult::new(
            result_keys::ALREADY_INSTALLED,
            "Python 已安装",
        ))
    } else {
        let message = format!("已安装 Python：{}", installed.join(", "));
        Ok(ComponentActionResult::with_versions(
            result_keys::INSTALLED,
            installed,
            message,
        ))
    }
}

/// Uninstall unified Python component (3.10 + 3.12).
pub(super) fn uninstall_component() -> Result<ComponentActionResult> {
    let py310_dir = get_python_runtime_dir(RUNTIME_PY310);
    let py312_dir = get_python_runtime_dir(RUNTIME_PY312);

    let mut removed = Vec::new();
    for dir in [&py310_dir, &py312_dir] {
        if dir.exists() {
            std::fs::remove_dir_all(dir)
                .map_err(|e| AppError::io(format!("Failed to remove Python runtime: {}", e)))?;
            removed.push(
                dir.file_name()
                    .unwrap_or_default()
                    .to_string_lossy()
                    .to_string(),
            );
        }
    }

    if removed.is_empty() {
        Ok(ComponentActionResult::new(
            result_keys::NOT_INSTALLED,
            "Python 组件未安装",
        ))
    } else {
        let message = format!("已卸载 Python：{}", removed.join(", "));
        Ok(ComponentActionResult::with_versions(
            result_keys::UNINSTALLED,
            removed,
            message,
        ))
    }
}

/// Reinstall unified Python component (3.10 + 3.12).
pub(super) async fn reinstall_component(
    client: &Client,
    app_handle: Option<&AppHandle>,
) -> Result<ComponentActionResult> {
    let py310_dir = get_python_runtime_dir(RUNTIME_PY310);
    let py312_dir = get_python_runtime_dir(RUNTIME_PY312);

    // Keep removal off snapshot probes (Windows locks in-use executables).
    {
        let _guard = super::COMPONENT_LOCK
            .lock()
            .unwrap_or_else(|p| p.into_inner());
        if py310_dir.exists() {
            std::fs::remove_dir_all(&py310_dir)
                .map_err(|e| AppError::io(format!("Failed to clean Python 3.10 runtime: {}", e)))?;
        }
        if py312_dir.exists() {
            std::fs::remove_dir_all(&py312_dir)
                .map_err(|e| AppError::io(format!("Failed to clean Python 3.12 runtime: {}", e)))?;
        }
    }

    let installed = install_missing_runtimes(client, app_handle).await?;
    let message = format!("已重新安装 Python：{}", installed.join(", "));
    Ok(ComponentActionResult::with_versions(
        result_keys::REINSTALLED,
        installed,
        message,
    ))
}

pub async fn pip_install_requirements(
    venv_python: &std::path::Path,
    core_path: &std::path::Path,
    config: &AppConfig,
) -> Result<()> {
    let requirements_path = core_path.join("requirements.txt");
    if !requirements_path.exists() {
        return Ok(());
    }

    let requirements_path_arg = requirements_path
        .to_str()
        .ok_or_else(|| AppError::io("requirements.txt path is not valid UTF-8"))?
        .to_string();
    let default_index = network_config::default_index(config);
    let new_path = crate::component::build_instance_path(venv_python, config.ignore_external_path)?;
    let proxy_env_vars = match network_config::proxy_env_vars(config) {
        Ok(vars) => vars,
        Err(e) => {
            log::warn!(
                "Failed to prepare proxy env for pip install: {}",
                log_redact::redact_text(&e.to_string())
            );
            Vec::new()
        }
    };

    let mut cmd = Command::new(venv_python);
    cmd.arg("-m")
        .arg("pip")
        .arg("install")
        .arg("-r")
        .arg(&requirements_path_arg)
        .arg("-i")
        .arg(&default_index)
        .env("PATH", new_path)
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
        .map_err(|e| AppError::python(format!("Failed to install requirements: {}", e)))?;

    if !output.status.success() {
        let stderr = String::from_utf8_lossy(&output.stderr);
        return Err(AppError::python(format!(
            "Failed to install requirements: {}",
            log_redact::redact_text(&stderr)
        )));
    }

    Ok(())
}

/// Create a virtual environment using the appropriate Python for the version.
pub async fn create_venv(venv_dir: &Path, version: &str) -> Result<()> {
    let python_exe = get_python_for_version(version)?;
    let venv_dir_arg = venv_dir
        .to_str()
        .ok_or_else(|| {
            AppError::python(format!(
                "venv path is not valid UTF-8: {}",
                log_redact::path_name(venv_dir)
            ))
        })?
        .to_string();

    if venv_dir.exists() {
        let venv_python = get_venv_python(venv_dir);
        if venv_python.exists() {
            return Ok(());
        }
        // Venv directory exists but Python executable is missing or corrupted, remove and recreate.
        std::fs::remove_dir_all(venv_dir)
            .map_err(|e| AppError::python(format!("Failed to remove corrupted venv: {}", e)))?;
    }

    let mut cmd = Command::new(&python_exe);

    #[cfg(target_os = "windows")]
    {
        use windows::Win32::System::Threading::CREATE_NO_WINDOW;
        cmd.creation_flags(CREATE_NO_WINDOW.0);
    }

    let output = cmd
        .args(["-m", "venv", &venv_dir_arg])
        .output()
        .await
        .map_err(|e| {
            log::error!("Failed to create venv: {}", e);
            AppError::python(format!("Failed to create venv: {}", e))
        })?;

    if !output.status.success() {
        let stderr = String::from_utf8_lossy(&output.stderr);
        return Err(AppError::python(format!(
            "Failed to create venv: {}",
            log_redact::redact_text(&stderr)
        )));
    }

    log::debug!("Venv created: {}", log_redact::path_name(venv_dir));

    Ok(())
}

pub(super) fn is_runtime_installed(runtime: &str) -> bool {
    let dir = get_python_runtime_dir(runtime);
    let exe = get_python_exe_path(&dir);
    exe.exists()
}

async fn install_missing_runtimes(
    client: &Client,
    app_handle: Option<&AppHandle>,
) -> Result<Vec<String>> {
    let mut versions = Vec::new();

    if !is_runtime_installed(RUNTIME_PY310) {
        let target_dir = get_python_runtime_dir(RUNTIME_PY310);
        let version = install_python_version(client, "3.10", &target_dir, app_handle).await?;
        versions.push(version);
    }
    if !is_runtime_installed(RUNTIME_PY312) {
        let target_dir = get_python_runtime_dir(RUNTIME_PY312);
        let version = install_python_version(client, "3.12", &target_dir, app_handle).await?;
        versions.push(version);
    }

    Ok(versions)
}

/// Download and install a specific Python version to the given directory.
async fn install_python_version(
    client: &Client,
    major_version: &str,
    target_dir: &std::path::Path,
    app_handle: Option<&AppHandle>,
) -> Result<String> {
    let (archive, python_version) = match load_config() {
        Ok(config) => {
            if let Some(base) = network_config::python_mirror(config.as_ref()) {
                find_mirror_python_archive(client, base, major_version, config.as_ref()).await?
            } else {
                find_github_python_archive(client, major_version, Some(config.as_ref())).await?
            }
        }
        Err(_) => find_github_python_archive(client, major_version, None).await?,
    };

    let archive_path = target_dir.join("python.tar.gz");
    install_from_archive_with_progress(
        client,
        &archive,
        target_dir,
        &archive_path,
        ArchiveFormat::TarGz,
        "python",
        app_handle,
    )
    .await?;

    let python_exe = get_python_exe_path(target_dir);
    if !python_exe.exists() {
        return Err(AppError::python(format!(
            "Python runtime extracted but executable not found: {}",
            log_redact::path_name(&python_exe)
        )));
    }

    Ok(python_version)
}

/// Build the download chain for an asset hosted on GitHub: through the
/// configured proxy first, direct GitHub as the fallback.
fn github_python_archive(
    config: Option<&AppConfig>,
    github_url: &str,
    version: String,
) -> (super::common::ComponentArchive, String) {
    let file_name = github_url
        .rsplit('/')
        .next()
        .map(decode_url_path_segment)
        .unwrap_or_default();
    let sums_url = github_url
        .rsplit_once('/')
        .map(|(release_root, _)| format!("{release_root}/SHA256SUMS"));

    let (urls, checksum_urls) = match config {
        Some(config) => {
            let checksum_urls = sums_url
                .map(|url| network_config::github_download_urls(config, &url))
                .unwrap_or_default();
            (
                network_config::github_download_urls(config, github_url),
                checksum_urls,
            )
        }
        None => {
            let checksum_urls = sums_url.into_iter().collect();
            (vec![github_url.to_string()], checksum_urls)
        }
    };

    (
        super::common::ComponentArchive {
            urls,
            file_name,
            checksum_urls,
        },
        version,
    )
}

async fn find_mirror_python_archive(
    client: &Client,
    base: &str,
    major_version: &str,
    config: &AppConfig,
) -> Result<(super::common::ComponentArchive, String)> {
    // The latest-only mirror no longer carries Python 3.10. Download its final
    // build from GitHub instead, still honoring the configured GitHub proxy.
    if major_version == "3.10" {
        let (url, version) = get_python310_asset().map_err(AppError::python)?;
        return Ok(github_python_archive(Some(config), &url, version));
    }

    let asset_names = fetch_python_asset_names(client, base).await?;
    let (asset_name, version) = find_python_asset_in_mirror(&asset_names, major_version)?;

    let mut urls = vec![network_config::build_mirror_python_asset_download_url(
        base,
        &asset_name,
    )];
    let mut checksum_urls = vec![network_config::build_mirror_python_asset_download_url(
        base,
        "SHA256SUMS",
    )];
    // python-build-standalone publishes SHA256SUMS next to the archives; the
    // GitHub release is the fallback when the mirror does not host it.
    if let Some(github_url) = network_config::python_build_standalone_asset_url(&asset_name) {
        urls.extend(network_config::github_download_urls(config, &github_url));
        if let Some((release_root, _)) = github_url.rsplit_once('/') {
            checksum_urls.extend(network_config::github_download_urls(
                config,
                &format!("{release_root}/SHA256SUMS"),
            ));
        }
    }

    Ok((
        super::common::ComponentArchive {
            urls,
            file_name: asset_name,
            checksum_urls,
        },
        version,
    ))
}

async fn find_github_python_archive(
    client: &Client,
    major_version: &str,
    config: Option<&AppConfig>,
) -> Result<(super::common::ComponentArchive, String)> {
    let (github_url, version) = find_github_python_asset(client, major_version).await?;
    Ok(github_python_archive(config, &github_url, version))
}

async fn find_github_python_asset(
    client: &Client,
    major_version: &str,
) -> Result<(String, String)> {
    if major_version == "3.10" {
        return get_python310_asset().map_err(AppError::python);
    }

    let releases = fetch_python_releases(client).await?;
    let arch_target = crate::platform::get_python_arch_target().map_err(AppError::python)?;

    select_python_asset_in_releases(&releases, major_version, arch_target)
        .map(|(asset, version)| (asset.browser_download_url.clone(), version))
        .ok_or_else(|| {
            AppError::python(format!(
                "No Python {} build found for current platform",
                major_version
            ))
        })
}

/// Find the asset and clean version for a major Python line (e.g. "3.12")
/// within a python-build-standalone release window. Releases arrive newest
/// first, so the first release carrying a matching asset wins. Shared by the
/// install flow and the update check so both resolve the same version.
pub(super) fn select_python_asset_in_releases<'a>(
    releases: &'a [GitHubRelease],
    major_version: &str,
    arch_target: &str,
) -> Option<(&'a GitHubAsset, String)> {
    releases.iter().find_map(|release| {
        select_python_asset_in_names(
            release.assets.iter().map(|asset| asset.name.as_str()),
            major_version,
            arch_target,
        )
        .and_then(|(name, version)| {
            release
                .assets
                .iter()
                .find(|asset| asset.name == name)
                .map(|asset| (asset, version))
        })
    })
}

/// Find the asset name and clean version for a major Python line within a
/// mirror's asset listing.
pub(super) fn select_python_asset_in_mirror(
    asset_names: &[String],
    major_version: &str,
    arch_target: &str,
) -> Option<(String, String)> {
    select_python_asset_in_names(
        asset_names.iter().map(String::as_str),
        major_version,
        arch_target,
    )
}

/// Match `cpython-<major>.<patch>+<tag>-<arch>-install_only_stripped.tar.gz`
/// and extract the clean version (e.g. "3.12.8").
fn select_python_asset_in_names<'a>(
    names: impl Iterator<Item = &'a str>,
    major_version: &str,
    arch_target: &str,
) -> Option<(String, String)> {
    let pattern_prefix = format!("cpython-{}", major_version);
    let pattern_suffix = format!("{}-install_only_stripped.tar.gz", arch_target);

    for name in names {
        if name.starts_with(&pattern_prefix) && name.ends_with(&pattern_suffix) {
            let version = name
                .strip_prefix("cpython-")
                .and_then(|s| s.split('+').next())
                .unwrap_or(major_version);
            return Some((name.to_string(), version.to_string()));
        }
    }

    None
}

pub(super) async fn fetch_python_asset_names(client: &Client, base: &str) -> Result<Vec<String>> {
    let resp = send_get(client, base, false)
        .await
        .map_err(|e| AppError::network(e.to_string()))?;
    ensure_success_status(&resp, AppError::network)?;
    let body = resp
        .text()
        .await
        .map_err(|e| AppError::network(format!("Failed to read response: {}", e)))?;

    let mut asset_names = Vec::new();

    for marker in ["href=\"", "href='"] {
        let mut rest = body.as_str();
        let quote = marker.chars().last().unwrap_or('"');

        while let Some(start) = rest.find(marker) {
            let fragment = &rest[start + marker.len()..];
            let Some(end) = fragment.find(quote) else {
                break;
            };
            push_python_asset_candidate(&mut asset_names, &fragment[..end]);
            rest = &fragment[end + 1..];
        }
    }

    if asset_names.is_empty() {
        for token in body.split_whitespace() {
            push_python_asset_candidate(&mut asset_names, token);
        }
    }

    if asset_names.is_empty() {
        return Err(AppError::python("Failed to parse python mirror asset list"));
    }

    Ok(asset_names)
}

fn push_python_asset_candidate(asset_names: &mut Vec<String>, candidate: &str) {
    let trimmed = candidate
        .trim()
        .trim_matches('"')
        .trim_matches('\'')
        .trim_matches('/');
    if trimmed.is_empty() || trimmed.starts_with('?') || trimmed.starts_with('#') {
        return;
    }

    let Some(name) = trimmed.rsplit('/').next() else {
        return;
    };
    let decoded_name = decode_url_path_segment(name);

    if !decoded_name.ends_with(".tar.gz") || asset_names.iter().any(|item| item == &decoded_name) {
        return;
    }

    asset_names.push(decoded_name);
}

fn find_python_asset_in_mirror(
    asset_names: &[String],
    major_version: &str,
) -> Result<(String, String)> {
    let arch_target = crate::platform::get_python_arch_target().map_err(AppError::python)?;

    select_python_asset_in_mirror(asset_names, major_version, arch_target).ok_or_else(|| {
        AppError::python(format!(
            "No Python {} asset found in mirror for current platform",
            major_version
        ))
    })
}

fn decode_url_path_segment(input: &str) -> String {
    let bytes = input.as_bytes();
    let mut decoded = Vec::with_capacity(bytes.len());
    let mut index = 0;

    while index < bytes.len() {
        if bytes[index] == b'%' && index + 2 < bytes.len() {
            let hi = hex_value(bytes[index + 1]);
            let lo = hex_value(bytes[index + 2]);
            if let (Some(hi), Some(lo)) = (hi, lo) {
                decoded.push((hi << 4) | lo);
                index += 3;
                continue;
            }
        }

        decoded.push(bytes[index]);
        index += 1;
    }

    String::from_utf8_lossy(&decoded).into_owned()
}

fn hex_value(byte: u8) -> Option<u8> {
    match byte {
        b'0'..=b'9' => Some(byte - b'0'),
        b'a'..=b'f' => Some(byte - b'a' + 10),
        b'A'..=b'F' => Some(byte - b'A' + 10),
        _ => None,
    }
}

#[cfg(test)]
mod tests {
    use super::{select_python_asset_in_mirror, select_python_asset_in_releases};
    use crate::github::{GitHubAsset, GitHubRelease};

    const ARCH: &str = "x86_64-pc-windows-msvc";

    fn asset(name: &str) -> GitHubAsset {
        GitHubAsset {
            name: name.to_string(),
            browser_download_url: format!("https://example.com/{name}"),
            size: 1,
        }
    }

    fn release(tag: &str, names: &[&str]) -> GitHubRelease {
        GitHubRelease {
            tag_name: tag.to_string(),
            name: tag.to_string(),
            published_at: String::new(),
            prerelease: false,
            assets: names.iter().map(|name| asset(name)).collect(),
            html_url: String::new(),
            body: None,
        }
    }

    #[test]
    fn release_window_resolves_the_newest_matching_312_build() {
        let releases = vec![
            release(
                "20261124",
                &[
                    "cpython-3.14.0+20261124-x86_64-pc-windows-msvc-install_only_stripped.tar.gz",
                    "cpython-3.12.12+20261124-x86_64-pc-windows-msvc-install_only_stripped.tar.gz",
                    "cpython-3.12.12+20261124-aarch64-apple-darwin-install_only_stripped.tar.gz",
                ],
            ),
            release(
                "20261009",
                &["cpython-3.12.11+20261009-x86_64-pc-windows-msvc-install_only_stripped.tar.gz"],
            ),
        ];

        let selected = select_python_asset_in_releases(&releases, "3.12", ARCH);
        assert_eq!(
            selected.map(|(_, version)| version).as_deref(),
            Some("3.12.12")
        );

        // The pinned 3.10 line is absent from the moving release window, and a
        // missing platform build resolves to nothing.
        assert!(select_python_asset_in_releases(&releases, "3.10", ARCH).is_none());
        assert!(select_python_asset_in_releases(&releases, "3.13", ARCH).is_none());
    }

    #[test]
    fn mirror_listing_resolves_the_matching_312_build() {
        let names = vec![
            "SHA256SUMS".to_string(),
            "cpython-3.13.1+20261124-x86_64-pc-windows-msvc-install_only_stripped.tar.gz"
                .to_string(),
            "cpython-3.12.12+20261124-x86_64-pc-windows-msvc-install_only_stripped.tar.gz"
                .to_string(),
        ];

        let selected = select_python_asset_in_mirror(&names, "3.12", ARCH);
        assert_eq!(
            selected.map(|(_, version)| version).as_deref(),
            Some("3.12.12")
        );
        assert!(select_python_asset_in_mirror(&names, "3.10", ARCH).is_none());
    }
}
