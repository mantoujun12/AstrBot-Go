use std::ffi::{OsStr, OsString};

use reqwest::Client;
use serde::Deserialize;
use tauri::AppHandle;

use super::common::install_from_archive_with_progress;
use super::types::{result_keys, ComponentActionResult};
use super::version;
use crate::archive::ArchiveFormat;
use crate::config::load_config;
use crate::error::{AppError, Result};
use crate::network_config;
use crate::platform::get_nodejs_os_arch;
use crate::utils::index_url::join_url;
use crate::utils::log_redact;
use crate::utils::net::fetch_json;
use crate::utils::paths::{
    get_component_dir, get_node_exe_path, get_nodejs_npm_cache, get_nodejs_npm_prefix,
    get_npm_exe_path, get_npm_prefix_modules_dir, get_npx_exe_path,
};

#[derive(Deserialize)]
pub(super) struct NodeVersionEntry {
    pub(super) version: String,
    lts: LtsField,
}

#[derive(Deserialize)]
#[serde(untagged)]
enum LtsField {
    Bool(#[allow(dead_code)] bool),
    Name(#[allow(dead_code)] String),
}

impl LtsField {
    fn is_lts(&self) -> bool {
        matches!(self, Self::Name(_))
    }
}

/// Pick the latest LTS entry from a Node.js release index. The index is
/// ordered newest first, so the first LTS entry wins. Shared by the install
/// flow and the update check so both resolve the same version.
pub(super) fn select_latest_lts(entries: &[NodeVersionEntry]) -> Option<String> {
    entries
        .iter()
        .find(|entry| entry.lts.is_lts())
        .map(|entry| entry.version.clone())
}

/// Resolve the latest Node.js LTS version from the first reachable download
/// root, trying the configured mirror before the official fallback.
pub(super) async fn fetch_latest_lts_version(client: &Client, roots: &[String]) -> Result<String> {
    let mut last_error = None;
    for root in roots {
        let index_url = join_url(root, "index.json");
        match fetch_json::<Vec<NodeVersionEntry>>(client, &index_url).await {
            Ok(entries) => match select_latest_lts(&entries) {
                Some(version) => return Ok(version),
                None => {
                    last_error = Some(AppError::network(format!(
                        "No LTS version found in Node.js version index at {index_url}"
                    )));
                }
            },
            Err(error) => last_error = Some(error),
        }
    }

    Err(last_error.unwrap_or_else(|| AppError::network("No Node.js download root configured")))
}

/// Check whether Node.js (LTS) is installed.
pub fn is_nodejs_installed() -> bool {
    let dir = get_component_dir("nodejs");
    let exe = get_node_exe_path(&dir);
    exe.exists()
}

/// Detect the installed Node.js version by running its executable.
pub fn detect_nodejs_version() -> Option<String> {
    let exe = get_node_exe_path(&get_component_dir("nodejs"));
    let raw = version::probe_exe_version(&exe)?;
    version::parse_version_output(&raw, "v")
}

/// Build Node.js environment variables (component-level isolation).
///
/// Returns a list of (key, value) pairs. Each npm config variable is emitted in
/// both uppercase and lowercase forms for maximum compatibility.
/// Returns an empty vec if Node.js is not installed.
pub fn build_nodejs_env_vars() -> Vec<(OsString, OsString)> {
    let nodejs_dir = get_component_dir("nodejs");
    if !get_node_exe_path(&nodejs_dir).exists() {
        return Vec::new();
    }

    let npm_prefix = get_nodejs_npm_prefix();
    let npm_cache = get_nodejs_npm_cache();

    // Ensure the directories exist; a broken npm env must be visible in the
    // logs instead of failing silently deep inside npm.
    if let Err(e) = std::fs::create_dir_all(&npm_prefix) {
        log::warn!(
            "Failed to create npm prefix directory {}: {}",
            log_redact::path_name(&npm_prefix),
            e
        );
    }
    if let Err(e) = std::fs::create_dir_all(&npm_cache) {
        log::warn!(
            "Failed to create npm cache directory {}: {}",
            log_redact::path_name(&npm_cache),
            e
        );
    }

    let modules_dir = get_npm_prefix_modules_dir(&npm_prefix);

    let mut vars: Vec<(OsString, OsString)> = Vec::new();

    // Helper: push both UPPER and lower case versions
    let mut push_both = |upper: &str, lower: &str, val: &OsStr| {
        vars.push((upper.into(), val.to_os_string()));
        vars.push((lower.into(), val.to_os_string()));
    };

    push_both("NODE_PATH", "node_path", modules_dir.as_os_str());
    push_both(
        "NPM_CONFIG_PREFIX",
        "npm_config_prefix",
        npm_prefix.as_os_str(),
    );
    push_both(
        "NPM_CONFIG_CACHE",
        "npm_config_cache",
        npm_cache.as_os_str(),
    );

    // Point globalconfig / userconfig to files inside our prefix so npm never
    // reads the system-wide or user-level npmrc that could override isolation.
    let global_npmrc = npm_prefix.join("etc").join("npmrc");
    push_both(
        "NPM_CONFIG_GLOBALCONFIG",
        "npm_config_globalconfig",
        global_npmrc.as_os_str(),
    );
    // npm-globalconfig is an alias recognised by some npm versions
    push_both(
        "NPM_CONFIG_NPM_GLOBALCONFIG",
        "npm_config_npm_globalconfig",
        global_npmrc.as_os_str(),
    );
    let user_npmrc = npm_prefix.join(".npmrc");
    push_both(
        "NPM_CONFIG_USERCONFIG",
        "npm_config_userconfig",
        user_npmrc.as_os_str(),
    );

    if let Ok(config) = load_config() {
        if let Some(npm_registry) = network_config::npm_registry(config.as_ref()) {
            push_both(
                "NPM_CONFIG_REGISTRY",
                "npm_config_registry",
                OsStr::new(&npm_registry),
            );
        }
    }

    vars
}

/// Install Node.js LTS if not already installed.
pub async fn install_nodejs(
    client: &Client,
    app_handle: Option<&AppHandle>,
) -> Result<ComponentActionResult> {
    if is_nodejs_installed() {
        return Ok(ComponentActionResult::new(
            result_keys::ALREADY_INSTALLED,
            "Node.js (LTS) 已安装",
        ));
    }
    let version = do_install_nodejs(client, app_handle).await?;
    let message = format!("已安装 Node.js (LTS)：{}", version);
    Ok(ComponentActionResult::with_versions(
        result_keys::INSTALLED,
        vec![version],
        message,
    ))
}

/// Uninstall Node.js LTS.
pub fn uninstall_nodejs() -> Result<ComponentActionResult> {
    let dir = get_component_dir("nodejs");
    if dir.exists() {
        std::fs::remove_dir_all(&dir)
            .map_err(|e| AppError::io(format!("Failed to remove Node.js: {}", e)))?;
        Ok(ComponentActionResult::new(
            result_keys::UNINSTALLED,
            "已卸载 Node.js (LTS)",
        ))
    } else {
        Ok(ComponentActionResult::new(
            result_keys::NOT_INSTALLED,
            "Node.js (LTS) 组件未安装",
        ))
    }
}

/// Reinstall Node.js LTS (always removes existing and re-downloads).
pub async fn reinstall_nodejs(
    client: &Client,
    app_handle: Option<&AppHandle>,
) -> Result<ComponentActionResult> {
    let version = do_install_nodejs(client, app_handle).await?;
    let message = format!("已重新安装 Node.js (LTS)：{}", version);
    Ok(ComponentActionResult::with_versions(
        result_keys::REINSTALLED,
        vec![version],
        message,
    ))
}

async fn do_install_nodejs(client: &Client, app_handle: Option<&AppHandle>) -> Result<String> {
    let target_dir = get_component_dir("nodejs");

    // Download roots: configured mirror first, official nodejs.org fallback.
    let roots = match load_config() {
        Ok(config) => network_config::nodejs_download_roots(config.as_ref()),
        Err(_) => vec!["https://nodejs.org/dist".to_string()],
    };

    // Fetch version index and find latest LTS
    let version = fetch_latest_lts_version(client, &roots).await?;

    // Determine platform
    let (os, arch) =
        get_nodejs_os_arch().map_err(|e| AppError::io(format!("Unsupported platform: {}", e)))?;

    // Build the download and checksum chains.
    let is_windows = os == "win";
    let ext = if is_windows { "zip" } else { "tar.gz" };
    let filename = format!("node-{}-{}-{}.{}", version, os, arch, ext);
    let archive = super::common::ComponentArchive {
        urls: roots
            .iter()
            .map(|root| join_url(root, &format!("{version}/{filename}")))
            .collect(),
        file_name: filename.clone(),
        // Node.js publishes SHASUMS256.txt next to the archives.
        checksum_urls: roots
            .iter()
            .map(|root| join_url(root, &format!("{version}/SHASUMS256.txt")))
            .collect(),
    };

    let archive_path = if is_windows {
        target_dir.join("node.zip")
    } else {
        target_dir.join("node.tar.gz")
    };
    let archive_format = if is_windows {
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
        // Must match frontend component id (ComponentId::Nodejs.dir_name() == "nodejs").
        "nodejs",
        app_handle,
    )
    .await?;

    // Verify node and npm executables
    let node_exe = get_node_exe_path(&target_dir);
    if !node_exe.exists() {
        return Err(AppError::io(format!(
            "Node.js {} extracted but node executable not found: {}",
            version,
            log_redact::path_name(&node_exe)
        )));
    }
    let npm_exe = get_npm_exe_path(&target_dir);
    if !npm_exe.exists() {
        return Err(AppError::io(format!(
            "Node.js {} extracted but npm executable not found: {}",
            version,
            log_redact::path_name(&npm_exe)
        )));
    }
    let npx_exe = get_npx_exe_path(&target_dir);
    if !npx_exe.exists() {
        return Err(AppError::io(format!(
            "Node.js {} extracted but npx executable not found: {}",
            version,
            log_redact::path_name(&npx_exe)
        )));
    }

    Ok(version)
}

#[cfg(test)]
mod tests {
    use super::{select_latest_lts, NodeVersionEntry};
    use crate::error::Result;

    #[test]
    fn latest_lts_comes_from_the_first_lts_entry_of_the_index() -> Result<()> {
        // Mirrors the Node.js dist index.json payload: newest first, `lts` is
        // either false or the LTS line name.
        let entries: Vec<NodeVersionEntry> = serde_json::from_str(
            r#"[
                {"version":"v24.5.0","lts":false},
                {"version":"v22.20.0","lts":"Jod"},
                {"version":"v22.19.0","lts":"Jod"},
                {"version":"v20.19.5","lts":"Iron"}
            ]"#,
        )?;

        assert_eq!(select_latest_lts(&entries).as_deref(), Some("v22.20.0"));
        assert_eq!(select_latest_lts(&[]), None);
        Ok(())
    }
}
