//! Runtime component update checks (Node.js LTS, uv, Python 3.12).
//!
//! Latest-version resolution reuses the install flow's helpers, so an
//! "update available" result always matches what a reinstall would download.
//! Resolved versions are cached in memory and on disk with an 8-hour TTL;
//! when a refresh fails, the stale entry is served instead of failing the
//! check. Each component resolves independently, so one failing source never
//! blocks the others.

use std::collections::HashMap;
use std::fs;
use std::future::Future;
use std::sync::{OnceLock, RwLock};
use std::time::{SystemTime, UNIX_EPOCH};

use reqwest::Client;
use semver::Version;
use serde::{Deserialize, Serialize};

use super::types::ComponentId;
use super::{common, nodejs, python, uv, version};
use crate::config::{load_config, AppConfig};
use crate::error::{AppError, Result};
use crate::github::fetch_python_releases;
use crate::network_config;
use crate::utils::fs_ops::{self, unique_sibling_path, JsonPublish, JsonWriteError};
use crate::utils::log_redact;
use crate::utils::paths::{component_updates_cache_path, ensure_data_dirs};
use crate::utils::sync::{read_lock_recover, write_lock_recover};

const CACHE_TTL_MS: u64 = 8 * 60 * 60 * 1000;

const KEY_NODEJS: &str = "nodejs";
const KEY_UV: &str = "uv";
const KEY_PYTHON312: &str = "python312";

/// Python 3.12 is the only runtime line eligible for updates: 3.10 is pinned
/// to its final python-build-standalone build by policy and never checked.
const PYTHON_UPDATE_MAJOR: &str = "3.12";

static LATEST_CACHE: OnceLock<RwLock<HashMap<String, CachedLatest>>> = OnceLock::new();

#[derive(Debug, Clone, Serialize, Deserialize)]
struct CachedLatest {
    version: String,
    fetched_at_ms: u64,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
#[serde(rename_all = "snake_case")]
pub enum ComponentUpdateState {
    Available,
    UpToDate,
    Disabled,
    Unknown,
    Error,
}

#[derive(Debug, Clone, Serialize)]
pub struct ComponentUpdateInfo {
    pub component_id: String,
    /// Runtime the check targets inside the component (e.g. `py312`).
    pub runtime_id: String,
    pub installed_version: Option<String>,
    pub latest_version: Option<String>,
    pub state: ComponentUpdateState,
    pub error: Option<String>,
}

#[derive(Debug, Clone, Serialize)]
pub struct ComponentUpdateCheckResult {
    pub check_enabled: bool,
    pub components: Vec<ComponentUpdateInfo>,
}

fn latest_cache() -> &'static RwLock<HashMap<String, CachedLatest>> {
    LATEST_CACHE.get_or_init(|| RwLock::new(HashMap::new()))
}

fn now_ms() -> u64 {
    let elapsed = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .unwrap_or_default()
        .as_millis();

    u64::try_from(elapsed).unwrap_or(u64::MAX)
}

fn load_cache_from_disk() -> HashMap<String, CachedLatest> {
    let path = component_updates_cache_path();
    if !path.exists() {
        return HashMap::new();
    }

    let content = match fs::read_to_string(&path) {
        Ok(content) => content,
        Err(e) => {
            log::warn!(
                "Failed to read component updates cache from {}: {}",
                log_redact::path_name(&path),
                e
            );
            return HashMap::new();
        }
    };

    match serde_json::from_str::<HashMap<String, CachedLatest>>(&content) {
        Ok(cache) => cache,
        Err(e) => {
            log::warn!(
                "Failed to parse component updates cache from {}: {}",
                log_redact::path_name(&path),
                e
            );
            HashMap::new()
        }
    }
}

fn save_cache_to_disk(entries: &HashMap<String, CachedLatest>) {
    if let Err(e) = ensure_data_dirs() {
        log::warn!(
            "Failed to ensure data dirs before saving component updates cache: {}",
            e
        );
        return;
    }

    let path = component_updates_cache_path();
    let temp_path = match unique_sibling_path(&path, "tmp") {
        Ok(temp) => temp,
        Err(e) => {
            log::warn!(
                "Failed to prepare temp file for component updates cache: {}",
                e
            );
            return;
        }
    };
    match fs_ops::write_json_atomic(&path, entries, &temp_path, JsonPublish::Swap, false) {
        Ok(()) => {}
        Err(JsonWriteError::Serialize(e)) => {
            log::warn!("Failed to serialize component updates cache: {}", e);
        }
        Err(JsonWriteError::WriteTemp(e)) | Err(JsonWriteError::Publish(e)) => {
            let _ = fs::remove_file(&temp_path);
            log::warn!(
                "Failed to write component updates cache to {}: {}",
                log_redact::path_name(&path),
                e
            );
        }

        // Unreachable in practice: the cache never restricts permissions.
        #[cfg(unix)]
        Err(JsonWriteError::RestrictPermissions(_)) => {}
    }
}

/// Load the on-disk cache into memory. Called once at startup.
pub fn init_component_updates_cache() {
    *write_lock_recover(latest_cache(), "LATEST_CACHE") = load_cache_from_disk();
}

enum CacheDecision {
    Fresh(String),
    Stale(String),
    Miss,
}

fn decide_cached(entry: Option<&CachedLatest>, now_ms: u64, force_refresh: bool) -> CacheDecision {
    match entry {
        Some(entry)
            if !force_refresh && now_ms.saturating_sub(entry.fetched_at_ms) < CACHE_TTL_MS =>
        {
            CacheDecision::Fresh(entry.version.clone())
        }
        Some(entry) => CacheDecision::Stale(entry.version.clone()),
        None => CacheDecision::Miss,
    }
}

/// Resolve one component's latest version through the cache: fresh entries
/// short-circuit, successful fetches refresh memory and disk, and failures
/// fall back to the stale entry when one exists.
async fn resolve_with_cache<F, Fut>(
    key: &str,
    force_refresh: bool,
    fetch: F,
) -> std::result::Result<String, String>
where
    F: FnOnce() -> Fut,
    Fut: Future<Output = Result<String>>,
{
    let cached = read_lock_recover(latest_cache(), "LATEST_CACHE")
        .get(key)
        .cloned();

    if let CacheDecision::Fresh(version) = decide_cached(cached.as_ref(), now_ms(), force_refresh) {
        return Ok(version);
    }

    match fetch().await {
        Ok(version) => {
            let entry = CachedLatest {
                version: version.clone(),
                fetched_at_ms: now_ms(),
            };
            let snapshot = {
                let mut guard = write_lock_recover(latest_cache(), "LATEST_CACHE");
                guard.insert(key.to_string(), entry);
                guard.clone()
            };
            save_cache_to_disk(&snapshot);
            Ok(version)
        }
        Err(error) => {
            let message = log_redact::redact_text(&error.to_string());
            match decide_cached(cached.as_ref(), now_ms(), true) {
                CacheDecision::Fresh(version) | CacheDecision::Stale(version) => {
                    log::warn!(
                        "Component update check for {key} failed, serving stale cache: {message}"
                    );
                    Ok(version)
                }
                CacheDecision::Miss => Err(message),
            }
        }
    }
}

/// Parse a version that may carry a `v` prefix (Node.js index entries, uv
/// release tags).
fn parse_version(value: &str) -> Option<Version> {
    let trimmed = value.trim();
    let stripped = trimmed
        .strip_prefix('v')
        .or_else(|| trimmed.strip_prefix('V'))
        .unwrap_or(trimmed);
    Version::parse(stripped).ok()
}

/// Strip a leading `v` so reported latest versions match the format of the
/// detected installed versions.
fn normalize_version(value: &str) -> String {
    let trimmed = value.trim();
    trimmed
        .strip_prefix('v')
        .or_else(|| trimmed.strip_prefix('V'))
        .unwrap_or(trimmed)
        .to_string()
}

fn is_newer(latest: &str, installed: &str) -> Option<bool> {
    let latest = parse_version(latest)?;
    let installed = parse_version(installed)?;
    Some(latest > installed)
}

/// Assemble one component's update info. `resolved_latest` is `None` when the
/// check is disabled, `Some(Err)` when resolution failed without a stale
/// cache entry to fall back to.
fn build_component_update_info(
    component_id: ComponentId,
    runtime_id: &str,
    installed_version: Option<String>,
    resolved_latest: Option<std::result::Result<String, String>>,
) -> ComponentUpdateInfo {
    let (latest_version, error, state) = match resolved_latest {
        None => (None, None, ComponentUpdateState::Disabled),
        Some(Err(message)) => (None, Some(message), ComponentUpdateState::Error),
        Some(Ok(latest)) => {
            let latest = normalize_version(&latest);
            let state = match installed_version.as_deref() {
                Some(installed) => match is_newer(&latest, installed) {
                    Some(true) => ComponentUpdateState::Available,
                    Some(false) => ComponentUpdateState::UpToDate,
                    None => ComponentUpdateState::Unknown,
                },
                // Not installed or undetectable: nothing to compare against.
                None => ComponentUpdateState::Unknown,
            };
            (Some(latest), None, state)
        }
    };

    ComponentUpdateInfo {
        component_id: component_id.dir_name().to_string(),
        runtime_id: runtime_id.to_string(),
        installed_version,
        latest_version,
        state,
        error,
    }
}

async fn resolve_latest_nodejs(
    client: &Client,
    config: &AppConfig,
    force_refresh: bool,
) -> std::result::Result<String, String> {
    resolve_with_cache(KEY_NODEJS, force_refresh, || async {
        let roots = network_config::nodejs_download_roots(config);
        let latest = nodejs::fetch_latest_lts_version(client, &roots).await?;
        Ok(normalize_version(&latest))
    })
    .await
}

async fn resolve_latest_uv(
    client: &Client,
    force_refresh: bool,
) -> std::result::Result<String, String> {
    resolve_with_cache(KEY_UV, force_refresh, || async {
        uv::fetch_latest_uv_version(client).await
    })
    .await
}

async fn resolve_latest_python(
    client: &Client,
    config: &AppConfig,
    force_refresh: bool,
) -> std::result::Result<String, String> {
    resolve_with_cache(KEY_PYTHON312, force_refresh, || async {
        let arch_target = crate::platform::get_python_arch_target().map_err(AppError::python)?;
        if let Some(base) = network_config::python_mirror(config) {
            let asset_names = python::fetch_python_asset_names(client, base).await?;
            python::select_python_asset_in_mirror(&asset_names, PYTHON_UPDATE_MAJOR, arch_target)
                .map(|(_, version)| version)
                .ok_or_else(|| {
                    AppError::python(format!(
                        "No Python {PYTHON_UPDATE_MAJOR} asset found in mirror for current platform"
                    ))
                })
        } else {
            let releases = fetch_python_releases(client).await?;
            python::select_python_asset_in_releases(&releases, PYTHON_UPDATE_MAJOR, arch_target)
                .map(|(_, version)| version)
                .ok_or_else(|| {
                    AppError::python(format!(
                        "No Python {PYTHON_UPDATE_MAJOR} build found for current platform"
                    ))
                })
        }
    })
    .await
}

struct InstalledVersions {
    nodejs: Option<String>,
    uv: Option<String>,
    python312: Option<String>,
}

/// Detect installed versions through the shared probe cache (same keys as the
/// components snapshot, so a warm snapshot means no extra subprocesses).
fn gather_installed_versions() -> InstalledVersions {
    InstalledVersions {
        nodejs: version::cached_runtime_version("nodejs/nodejs", nodejs::detect_nodejs_version),
        uv: version::cached_runtime_version("uv/uv", uv::detect_uv_version),
        python312: version::cached_runtime_version(
            &format!("python/{}", python::RUNTIME_PY312),
            || python::runtime_version(python::RUNTIME_PY312),
        ),
    }
}

pub async fn check_component_updates(force_refresh: bool) -> Result<ComponentUpdateCheckResult> {
    let config = load_config()?;
    let check_enabled = config.check_component_update;

    // Probes launch executables on cache misses; keep them off the async
    // runtime.
    let installed = tokio::task::spawn_blocking(gather_installed_versions)
        .await
        .map_err(|e| AppError::process(format!("Component version probe task panicked: {e}")))?;

    if !check_enabled {
        return Ok(ComponentUpdateCheckResult {
            check_enabled: false,
            components: vec![
                build_component_update_info(
                    ComponentId::Python,
                    python::RUNTIME_PY312,
                    installed.python312,
                    None,
                ),
                build_component_update_info(ComponentId::Nodejs, "nodejs", installed.nodejs, None),
                build_component_update_info(ComponentId::UV, "uv", installed.uv, None),
            ],
        });
    }

    let client = common::runtime_client(Some(config.as_ref()))?;
    let (nodejs_latest, uv_latest, python_latest) = tokio::join!(
        resolve_latest_nodejs(&client, config.as_ref(), force_refresh),
        resolve_latest_uv(&client, force_refresh),
        resolve_latest_python(&client, config.as_ref(), force_refresh),
    );

    Ok(ComponentUpdateCheckResult {
        check_enabled: true,
        components: vec![
            build_component_update_info(
                ComponentId::Python,
                python::RUNTIME_PY312,
                installed.python312,
                Some(python_latest),
            ),
            build_component_update_info(
                ComponentId::Nodejs,
                "nodejs",
                installed.nodejs,
                Some(nodejs_latest),
            ),
            build_component_update_info(ComponentId::UV, "uv", installed.uv, Some(uv_latest)),
        ],
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    fn entry(version: &str, fetched_at_ms: u64) -> CachedLatest {
        CachedLatest {
            version: version.to_string(),
            fetched_at_ms,
        }
    }

    #[test]
    fn cache_decision_respects_ttl_and_force_refresh() {
        let fresh = entry("1.0.0", 1_000);
        assert!(matches!(
            decide_cached(Some(&fresh), 1_000 + CACHE_TTL_MS - 1, false),
            CacheDecision::Fresh(version) if version == "1.0.0"
        ));
        // Expired entries degrade to stale fallbacks, as do fresh ones when a
        // refresh is forced.
        assert!(matches!(
            decide_cached(Some(&fresh), 1_000 + CACHE_TTL_MS, false),
            CacheDecision::Stale(version) if version == "1.0.0"
        ));
        assert!(matches!(
            decide_cached(Some(&fresh), 1_001, true),
            CacheDecision::Stale(version) if version == "1.0.0"
        ));
        assert!(matches!(
            decide_cached(None, 1_000, false),
            CacheDecision::Miss
        ));
    }

    #[test]
    fn version_comparison_normalizes_v_prefixes() {
        assert_eq!(is_newer("v22.11.0", "22.10.0"), Some(true));
        assert_eq!(is_newer("22.11.0", "v22.11.0"), Some(false));
        assert_eq!(is_newer("0.9.5", "0.9.4"), Some(true));
        assert_eq!(is_newer("garbage", "1.0.0"), None);
        assert_eq!(is_newer("1.0.0", "custom-build"), None);
        assert_eq!(normalize_version("v22.11.0"), "22.11.0");
        assert_eq!(normalize_version(" 3.12.12 "), "3.12.12");
    }

    #[test]
    fn update_info_covers_disabled_error_and_unknown_states() {
        let disabled =
            build_component_update_info(ComponentId::Nodejs, "nodejs", Some("22.0.0".into()), None);
        assert_eq!(disabled.state, ComponentUpdateState::Disabled);
        assert_eq!(disabled.latest_version, None);
        assert_eq!(disabled.error, None);

        let failed = build_component_update_info(
            ComponentId::Nodejs,
            "nodejs",
            Some("22.0.0".into()),
            Some(Err("network unreachable".into())),
        );
        assert_eq!(failed.state, ComponentUpdateState::Error);
        assert_eq!(failed.error.as_deref(), Some("network unreachable"));

        let not_installed =
            build_component_update_info(ComponentId::UV, "uv", None, Some(Ok("0.9.5".into())));
        assert_eq!(not_installed.state, ComponentUpdateState::Unknown);
        assert_eq!(not_installed.latest_version.as_deref(), Some("0.9.5"));
    }

    #[test]
    fn update_info_compares_installed_against_latest() {
        let available = build_component_update_info(
            ComponentId::Nodejs,
            "nodejs",
            Some("22.10.0".into()),
            Some(Ok("v22.11.0".into())),
        );
        assert_eq!(available.state, ComponentUpdateState::Available);
        // The reported latest version drops the `v` prefix so it matches the
        // detected version format.
        assert_eq!(available.latest_version.as_deref(), Some("22.11.0"));

        let up_to_date = build_component_update_info(
            ComponentId::Python,
            python::RUNTIME_PY312,
            Some("3.12.12".into()),
            Some(Ok("3.12.12".into())),
        );
        assert_eq!(up_to_date.state, ComponentUpdateState::UpToDate);

        let ahead = build_component_update_info(
            ComponentId::UV,
            "uv",
            Some("0.10.0".into()),
            Some(Ok("0.9.5".into())),
        );
        assert_eq!(ahead.state, ComponentUpdateState::UpToDate);

        let unparsable = build_component_update_info(
            ComponentId::UV,
            "uv",
            Some("custom".into()),
            Some(Ok("0.9.5".into())),
        );
        assert_eq!(unparsable.state, ComponentUpdateState::Unknown);
    }
}
