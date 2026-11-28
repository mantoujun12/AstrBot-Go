//! Centralized path utilities for the application.

use std::fs;
use std::path::{Path, PathBuf};
use std::sync::RwLock;

use once_cell::sync::Lazy;

use crate::error::{AppError, Result};
use crate::i18n::current_locale;
use crate::utils::fs_ops::{replace_file_atomically, unique_sibling_path};
use crate::utils::log_redact;
use crate::utils::sync::{read_lock_recover, write_lock_recover};

/// Directory (under the OS config directory) used for launcher-internal files
/// that must live outside the user-selectable data directory, such as the
/// data directory override itself.
const LAUNCHER_CONFIG_SUBDIR: &str = "com.github.mantoujun12.astrbot-go";

/// File storing the user-configured data directory override.
const DATA_DIR_OVERRIDE_FILE: &str = ".data-dir.json";

/// Resolved data directory. Initialized from the override file (if any) or the
/// default location on first use, and re-resolved whenever the override
/// changes.
static DATA_DIR_CACHE: Lazy<RwLock<PathBuf>> =
    Lazy::new(|| RwLock::new(load_data_dir_override().unwrap_or_else(default_data_dir)));

/// Get the launcher config directory (`<config_dir>/com.github.mantoujun12.astrbot-go`).
pub(crate) fn launcher_config_dir() -> Option<PathBuf> {
    dirs::config_dir().map(|dir| dir.join(LAUNCHER_CONFIG_SUBDIR))
}

fn data_dir_override_path() -> Option<PathBuf> {
    launcher_config_dir().map(|dir| dir.join(DATA_DIR_OVERRIDE_FILE))
}

/// The default data directory (~/.astrbot_go).
#[allow(clippy::expect_used)]
pub(crate) fn default_data_dir() -> PathBuf {
    let home = dirs::home_dir().expect("Cannot find home directory");
    home.join(".astrbot_go")
}

/// Validate a user-provided data directory path.
pub(crate) fn validate_data_dir(dir: &Path) -> Result<()> {
    if dir.as_os_str().is_empty() {
        return Err(AppError::other(current_locale().data_dir_empty()));
    }
    if !dir.is_absolute() {
        return Err(AppError::other(current_locale().data_dir_not_absolute()));
    }
    if dir.is_file() {
        return Err(AppError::other(current_locale().data_dir_is_file()));
    }
    Ok(())
}

#[derive(serde::Deserialize)]
struct DataDirOverrideFile {
    data_dir: String,
}

/// Load the data directory override from disk, if any.
fn load_data_dir_override() -> Option<PathBuf> {
    let path = data_dir_override_path()?;
    let content = fs::read_to_string(&path).ok()?;
    let parsed: DataDirOverrideFile = match serde_json::from_str(&content) {
        Ok(value) => value,
        Err(error) => {
            log::warn!(
                "Data dir override file is corrupted, ignoring it: {}",
                error
            );
            return None;
        }
    };
    let dir = PathBuf::from(parsed.data_dir.trim());
    if validate_data_dir(&dir).is_err() {
        log::warn!(
            "Stored data dir override is invalid, ignoring it: {}",
            log_redact::path_name(&dir)
        );
        return None;
    }
    Some(dir)
}

/// Get the root data directory for the application.
///
/// Uses the user-configured override if present, otherwise falls back to
/// the default (~/.astrbot_go).
pub(crate) fn get_data_dir() -> PathBuf {
    read_lock_recover(&DATA_DIR_CACHE, "DATA_DIR_CACHE").clone()
}

/// Persist a data directory override to disk, or remove the override file to
/// fall back to the default when `new_dir` is `None`.
fn persist_data_dir_override(new_dir: Option<&Path>) -> Result<()> {
    let config_dir = launcher_config_dir()
        .ok_or_else(|| AppError::other(current_locale().config_dir_unknown()))?;
    let override_path = config_dir.join(DATA_DIR_OVERRIDE_FILE);

    if let Some(dir) = new_dir {
        validate_data_dir(dir)?;
        fs::create_dir_all(&config_dir).map_err(|e| AppError::io(e.to_string()))?;
        let payload = serde_json::json!({ "data_dir": dir.to_string_lossy() });
        let temp_path = unique_sibling_path(&override_path, "tmp")?;
        fs::write(&temp_path, payload.to_string())
            .map_err(|e| AppError::io(e.to_string()))
            .inspect_err(|_| {
                let _ = fs::remove_file(&temp_path);
            })?;
        replace_file_atomically(&temp_path, &override_path)
            .map_err(|e| AppError::io(e.to_string()))
            .inspect_err(|_| {
                let _ = fs::remove_file(&temp_path);
            })?;
    } else {
        match fs::remove_file(&override_path) {
            Ok(()) => {}
            Err(e) if e.kind() == std::io::ErrorKind::NotFound => {}
            Err(e) => return Err(AppError::io(e.to_string())),
        }
    }
    Ok(())
}

/// Re-resolve the cached data directory from the override file.
fn recompute_data_dir_cache() {
    let dir = load_data_dir_override().unwrap_or_else(default_data_dir);
    let mut guard = write_lock_recover(&DATA_DIR_CACHE, "DATA_DIR_CACHE");
    *guard = dir;
}

/// Persist a new data directory override, or remove the override to fall back
/// to the default when `new_dir` is `None`.
///
/// Takes effect for all path helpers immediately and for the rest of the
/// application after a restart. Does not migrate any data.
pub(crate) fn set_data_dir_override(new_dir: Option<&Path>) -> Result<()> {
    persist_data_dir_override(new_dir)?;
    recompute_data_dir_cache();
    Ok(())
}

/// Get the path to the unified application config JSON file.
pub(crate) fn config_json_path() -> PathBuf {
    get_data_dir().join("config.json")
}

/// Get the path to the unified application manifest JSON file.
pub(crate) fn manifest_json_path() -> PathBuf {
    get_data_dir().join("manifest.json")
}

/// Get the path to the releases cache file.
pub(crate) fn version_list_cache_path() -> PathBuf {
    get_data_dir().join("version_list.json")
}

/// Get the path to the component update check cache file.
pub(crate) fn component_updates_cache_path() -> PathBuf {
    get_data_dir().join("component_updates.json")
}

/// Ensure all required data directories exist.
pub(crate) fn ensure_data_dirs() -> Result<()> {
    let base = get_data_dir();
    fs::create_dir_all(&base).map_err(|e| AppError::io(e.to_string()))?;

    let dirs = [
        base.join("components"),
        base.join("versions"),
        base.join("instances"),
        base.join("backups"),
    ];
    for dir in &dirs {
        fs::create_dir_all(dir).map_err(|e| AppError::io(e.to_string()))?;
    }
    Ok(())
}

/// Get the root directory for an instance.
pub(crate) fn get_instance_dir(instance_id: &str) -> PathBuf {
    get_data_dir().join("instances").join(instance_id)
}

/// Get the core directory for an instance.
pub(crate) fn get_instance_core_dir(instance_id: &str) -> PathBuf {
    get_instance_dir(instance_id).join("core")
}

/// Get the virtual environment directory for an instance.
pub(crate) fn get_instance_venv_dir(instance_id: &str) -> PathBuf {
    get_instance_dir(instance_id).join("venv")
}

/// Get the versions directory.
pub(crate) fn get_versions_dir() -> PathBuf {
    get_data_dir().join("versions")
}

/// Get the zip file path for a specific version (e.g., versions/v4.14.8.zip).
pub(crate) fn get_version_zip_path(version: &str) -> PathBuf {
    get_versions_dir().join(format!("{}.zip", version))
}

/// Get the backups directory.
pub(crate) fn get_backups_dir() -> PathBuf {
    get_data_dir().join("backups")
}

/// Get the root components directory.
pub(crate) fn get_components_dir() -> PathBuf {
    get_data_dir().join("components")
}

/// Get a specific component's directory.
pub(crate) fn get_component_dir(dir_name: &str) -> PathBuf {
    get_components_dir().join(dir_name)
}

/// Get Python runtime directory under the unified python component.
pub(crate) fn get_python_runtime_dir(runtime: &str) -> PathBuf {
    get_component_dir("python").join(runtime)
}

fn join_segments(base: &Path, segments: &[&str]) -> PathBuf {
    let mut path = base.to_path_buf();
    path.extend(segments);
    path
}

#[cfg(target_os = "windows")]
fn platform_join(base: &Path, windows_segments: &[&str], _unix_segments: &[&str]) -> PathBuf {
    join_segments(base, windows_segments)
}

#[cfg(not(target_os = "windows"))]
fn platform_join(base: &Path, _windows_segments: &[&str], unix_segments: &[&str]) -> PathBuf {
    join_segments(base, unix_segments)
}

/// Get the path to the Python executable for a standalone Python directory.
pub(crate) fn get_python_exe_path(python_dir: &Path) -> PathBuf {
    platform_join(python_dir, &["python.exe"], &["bin", "python3"])
}

/// Get the path to the Node.js executable for a standalone Node directory.
pub(crate) fn get_node_exe_path(node_dir: &Path) -> PathBuf {
    platform_join(node_dir, &["node.exe"], &["bin", "node"])
}

/// Get the path to the npm executable for a standalone Node directory.
pub(crate) fn get_npm_exe_path(node_dir: &Path) -> PathBuf {
    platform_join(node_dir, &["npm.cmd"], &["bin", "npm"])
}

/// Get the path to the npx executable for a standalone Node directory.
pub(crate) fn get_npx_exe_path(node_dir: &Path) -> PathBuf {
    platform_join(node_dir, &["npx.cmd"], &["bin", "npx"])
}

/// Get the bin directory for a standalone Node directory.
pub(crate) fn get_node_bin_dir(node_dir: &Path) -> PathBuf {
    platform_join(node_dir, &[], &["bin"])
}

/// Get the npm global install prefix directory (component-level, shared by all instances).
pub(crate) fn get_nodejs_npm_prefix() -> PathBuf {
    get_component_dir("nodejs")
}

/// Get the npm cache directory (component-level, shared by all instances).
pub(crate) fn get_nodejs_npm_cache() -> PathBuf {
    get_component_dir("nodejs").join(".npm_cache")
}

/// Get the shim scripts directory for Node.js.
pub(crate) fn get_nodejs_shim_dir() -> PathBuf {
    get_component_dir("nodejs").join("shims")
}

/// Get the bin directory under an npm prefix (where globally installed binaries go).
pub(crate) fn get_npm_prefix_bin_dir(npm_prefix: &Path) -> PathBuf {
    platform_join(npm_prefix, &[], &["bin"])
}

/// Get the node_modules directory under an npm prefix.
pub(crate) fn get_npm_prefix_modules_dir(npm_prefix: &Path) -> PathBuf {
    platform_join(npm_prefix, &["node_modules"], &["lib", "node_modules"])
}

/// Get the Python executable path within a virtual environment.
pub(crate) fn get_venv_python(venv_dir: &Path) -> PathBuf {
    platform_join(venv_dir, &["Scripts", "python.exe"], &["bin", "python"])
}

/// Get uv executable path within uv component directory.
pub(crate) fn get_uv_exe_path(uv_dir: &Path) -> PathBuf {
    platform_join(uv_dir, &["uv.exe"], &["uv"])
}

/// Get uvx executable path within uv component directory.
pub(crate) fn get_uvx_exe_path(uv_dir: &Path) -> PathBuf {
    platform_join(uv_dir, &["uvx.exe"], &["uvx"])
}

/// Get uv cache directory (component-level, shared by all instances).
pub(crate) fn get_uv_cache_dir() -> PathBuf {
    get_component_dir("uv").join("cache")
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn validate_data_dir_rejects_empty_and_relative_paths() {
        assert!(validate_data_dir(Path::new("")).is_err());
        assert!(validate_data_dir(Path::new("relative/dir")).is_err());

        let unused = std::env::temp_dir().join("astrbot-launcher-unused-dir");
        assert!(validate_data_dir(&unused).is_ok());
    }

    #[test]
    fn validate_data_dir_rejects_existing_files() -> std::result::Result<(), std::io::Error> {
        let file_path = std::env::temp_dir().join(format!(
            "astrbot-launcher-paths-file-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::write(&file_path, b"")?;

        assert!(validate_data_dir(&file_path).is_err());

        let _ = std::fs::remove_file(&file_path);
        Ok(())
    }

    #[test]
    fn exe_paths_follow_the_current_platform_layout() {
        let expect = |base: &Path, windows: &[&str], unix: &[&str]| {
            let segments = if cfg!(windows) { windows } else { unix };
            segments
                .iter()
                .fold(base.to_path_buf(), |path, segment| path.join(segment))
        };

        let base = Path::new("runtime");
        assert_eq!(
            get_python_exe_path(base),
            expect(base, &["python.exe"], &["bin", "python3"])
        );
        assert_eq!(
            get_node_exe_path(base),
            expect(base, &["node.exe"], &["bin", "node"])
        );
        assert_eq!(
            get_npm_exe_path(base),
            expect(base, &["npm.cmd"], &["bin", "npm"])
        );
        assert_eq!(
            get_npx_exe_path(base),
            expect(base, &["npx.cmd"], &["bin", "npx"])
        );
        assert_eq!(
            get_venv_python(base),
            expect(base, &["Scripts", "python.exe"], &["bin", "python"])
        );
        assert_eq!(get_uv_exe_path(base), expect(base, &["uv.exe"], &["uv"]));
        // Windows standalone dirs keep executables at the root, so the base
        // itself is the bin directory; Unix layouts nest under bin/.
        assert_eq!(get_node_bin_dir(base), expect(base, &[], &["bin"]));
    }
}
