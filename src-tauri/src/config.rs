use std::collections::HashMap;
use std::fs;
use std::path::Path;
use std::sync::{Arc, LazyLock, Mutex};

use serde::de::DeserializeOwned;
use serde::{Deserialize, Serialize};

use crate::error::{AppError, Result};
use crate::utils::fs_ops::{self, JsonPublish, JsonWriteError};
use crate::utils::log_redact;
use crate::utils::paths::{config_json_path, ensure_data_dirs, manifest_json_path};
use crate::utils::secrets;

static STORE_LOCK: LazyLock<Mutex<()>> = LazyLock::new(|| Mutex::new(()));

fn default_true() -> bool {
    true
}

pub const DEFAULT_INSTANCE_HOST: &str = "127.0.0.1";

fn default_instance_host() -> String {
    DEFAULT_INSTANCE_HOST.to_string()
}

fn default_auto_restart_max_retries() -> u32 {
    3
}

fn default_auto_restart_notify() -> bool {
    true
}

#[derive(Debug, Clone, Copy, Serialize, Deserialize, Default)]
#[serde(rename_all = "snake_case")]
pub enum ThemePreference {
    #[default]
    System,
    Light,
    Dark,
}

/// How the tray icon reacts to a right click.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Default)]
#[serde(rename_all = "snake_case")]
pub enum TrayStyle {
    NativeMenu,
    #[default]
    Panel,
}

impl<'de> Deserialize<'de> for TrayStyle {
    fn deserialize<D>(deserializer: D) -> std::result::Result<Self, D::Error>
    where
        D: serde::Deserializer<'de>,
    {
        // Malformed values (null, numbers, objects) and unknown strings from
        // another build must not invalidate the whole config record, which
        // would be reset as corrupted, so they degrade to the default style.
        let value = serde_json::Value::deserialize(deserializer)?;
        Ok(match value.as_str() {
            Some("native_menu") => Self::NativeMenu,
            _ => Self::Panel,
        })
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "snake_case")]
pub enum ReduceMotionPreference {
    #[default]
    System,
    On,
    Off,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
pub enum LanguagePreference {
    #[default]
    #[serde(rename = "system")]
    System,
    #[serde(rename = "zh-CN")]
    ZhCn,
    #[serde(rename = "en-US")]
    EnUs,
    #[serde(rename = "ru-RU")]
    RuRu,
    #[serde(rename = "ja-JP")]
    JaJp,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct AppConfig {
    #[serde(default)]
    pub github_proxy: String,
    #[serde(default)]
    pub proxy_url: String,
    #[serde(default)]
    pub proxy_port: String,
    #[serde(default)]
    pub proxy_username: String,
    /// Proxy password. At rest it lives in the OS keychain (see
    /// `utils::secrets`); this field only carries legacy plaintext that has
    /// not been migrated yet, or the fallback while no keychain is usable.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub proxy_password: String,
    /// Suppress keychain lookup after an explicit clear, even if deletion failed.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub(crate) proxy_password_cleared: bool,
    #[serde(default)]
    pub pypi_mirror: String,
    #[serde(default)]
    pub nodejs_mirror: String,
    #[serde(default)]
    pub npm_registry: String,
    #[serde(default)]
    pub python_mirror: String,
    #[serde(default)]
    pub uv_mirror: String,
    #[serde(default)]
    pub allow_local_dns_probe: bool,
    #[serde(default)]
    pub use_uv_for_deps: bool,
    #[serde(default = "default_true")]
    pub close_to_tray: bool,
    #[serde(default)]
    pub tray_style: TrayStyle,
    /// Persisted tray panel height in logical pixels; `None` until the panel
    /// has reported a height once.
    #[serde(default)]
    pub tray_panel_height: Option<f64>,
    #[serde(default)]
    pub autostart_minimize_to_tray: bool,
    #[serde(default = "default_true")]
    pub check_instance_update: bool,
    /// Check runtime components (Node.js, uv, Python 3.12) for updates.
    #[serde(default = "default_true")]
    pub check_component_update: bool,
    /// Check the launcher's own releases when the app starts.
    #[serde(default = "default_true")]
    pub auto_check_launcher_update: bool,
    /// Download and install a launcher update without asking. Only applies to
    /// the startup check; a manual check always asks before installing.
    #[serde(default)]
    pub auto_update_launcher: bool,
    #[serde(default)]
    pub persist_instance_state: bool,
    /// Master switch for OS notifications.
    #[serde(default = "default_true")]
    pub notifications_enabled: bool,
    /// OS notifications for resource alerts and unexpected instance exits.
    #[serde(default = "default_true")]
    pub notification_alerts_enabled: bool,
    /// OS notifications for task, scheduled-job, and launcher-update
    /// completions while the main window is hidden or unfocused.
    #[serde(default = "default_true")]
    pub notification_completions_enabled: bool,
    #[serde(default)]
    pub ignore_external_path: bool,
    #[serde(default)]
    pub use_short_instance_id: bool,
    #[serde(default)]
    pub lock_check_extension_whitelist: bool,
    /// Opt-in experimental command palette (Ctrl+K) in the launcher window.
    #[serde(default)]
    pub command_palette_enabled: bool,
    /// Discovery toggles per registered instance source; a missing entry means
    /// the source is enabled. Only explicit opt-outs are stored.
    #[serde(default)]
    pub instance_source_enabled: HashMap<String, bool>,
    /// Roots scanned by the directory-scan discovery source. Empty means the
    /// user's home directory is scanned.
    #[serde(default)]
    pub instance_scan_paths: Vec<String>,
    #[serde(default)]
    pub theme_preference: ThemePreference,
    #[serde(default)]
    pub language_preference: LanguagePreference,
    #[serde(default)]
    pub reduce_motion_preference: ReduceMotionPreference,
    #[serde(default)]
    pub ignored_launcher_version: String,
}

impl AppConfig {
    pub(crate) fn effective_proxy_password(&self) -> String {
        if self.proxy_password_cleared {
            return String::new();
        }
        secrets::resolve_secret(secrets::PROXY_PASSWORD_KEY, &self.proxy_password)
    }

    pub(crate) fn set_proxy_password(&mut self, password: String) {
        self.proxy_password_cleared = password.is_empty();
        if self.proxy_password_cleared {
            secrets::delete_secret(secrets::PROXY_PASSWORD_KEY);
            self.proxy_password.clear();
        } else if secrets::store_secret(secrets::PROXY_PASSWORD_KEY, &password) {
            self.proxy_password.clear();
        } else {
            self.proxy_password = password;
        }
    }
}

impl Default for AppConfig {
    fn default() -> Self {
        Self {
            github_proxy: String::new(),
            proxy_url: String::new(),
            proxy_port: String::new(),
            proxy_username: String::new(),
            proxy_password: String::new(),
            proxy_password_cleared: false,
            pypi_mirror: String::new(),
            nodejs_mirror: String::new(),
            npm_registry: String::new(),
            python_mirror: String::new(),
            uv_mirror: String::new(),
            allow_local_dns_probe: false,
            use_uv_for_deps: false,
            close_to_tray: true,
            tray_style: TrayStyle::Panel,
            tray_panel_height: None,
            autostart_minimize_to_tray: false,
            check_instance_update: true,
            check_component_update: true,
            auto_check_launcher_update: true,
            auto_update_launcher: false,
            persist_instance_state: false,
            notifications_enabled: true,
            notification_alerts_enabled: true,
            notification_completions_enabled: true,
            ignore_external_path: false,
            use_short_instance_id: false,
            lock_check_extension_whitelist: false,
            command_palette_enabled: false,
            instance_source_enabled: HashMap::new(),
            instance_scan_paths: Vec::new(),
            theme_preference: ThemePreference::System,
            language_preference: LanguagePreference::System,
            reduce_motion_preference: ReduceMotionPreference::System,
            ignored_launcher_version: String::new(),
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct AppManifest {
    #[serde(default)]
    pub instances: HashMap<String, InstanceConfig>,
    #[serde(default)]
    pub installed_versions: Vec<InstalledVersion>,
    #[serde(default)]
    pub tracked_instances_snapshot: Vec<String>,
}

/// Serialize and write a JSON record atomically (temp file + rename). The
/// temp file is restricted to owner-only access on Unix before the rename
/// publishes it; see `fs_ops::write_json_atomic`.
fn write_json_atomic<T: Serialize>(path: &Path, value: &T) -> Result<()> {
    ensure_data_dirs()?;
    let temp = path.with_extension("json.tmp");
    match fs_ops::write_json_atomic(path, value, &temp, JsonPublish::Rename, true) {
        Ok(()) => Ok(()),
        Err(JsonWriteError::Serialize(error)) => Err(AppError::config(error)),
        Err(JsonWriteError::WriteTemp(error)) => Err(AppError::config(format!(
            "write {}: {}",
            log_redact::path_name(path),
            error
        ))),
        #[cfg(unix)]
        Err(JsonWriteError::RestrictPermissions(error)) => Err(AppError::config(format!(
            "chmod {}: {}",
            log_redact::path_name(&temp),
            error
        ))),
        Err(JsonWriteError::Publish(error)) => Err(AppError::config(format!(
            "rename {}: {}",
            log_redact::path_name(path),
            error
        ))),
    }
}

/// Read a JSON record file, returning `None` when the file does not exist.
fn read_json_text(path: &Path) -> Result<Option<String>> {
    if !path.exists() {
        return Ok(None);
    }
    fs::read_to_string(path)
        .map(Some)
        .map_err(|e| AppError::config(format!("read {}: {}", log_redact::path_name(path), e)))
}

/// Read and parse a JSON record, falling back to its default value when the
/// file is missing or corrupted. Returns the value and whether the on-disk
/// copy was usable; corrupted files log a warning naming the record and the
/// caller's fallback action.
fn read_record_or_default<T>(path: &Path, label: &str, fallback: &str) -> Result<(T, bool)>
where
    T: DeserializeOwned + Default,
{
    match read_json_text(path)?.map(|text| serde_json::from_str::<T>(&text)) {
        Some(Ok(value)) => Ok((value, true)),
        Some(Err(error)) => {
            log::warn!("{label} record is corrupted JSON, {fallback}: {error}");
            Ok((T::default(), false))
        }
        None => Ok((T::default(), false)),
    }
}

fn write_config_record(path: &Path, config: AppConfig) -> Result<AppConfig> {
    write_json_atomic(path, &config)?;
    Ok(config)
}

/// Delete every `openapi_key` field left under `instances` by builds that
/// authenticated with an API key. The values are never read or logged; the
/// rewrite happens only when at least one stale field was found.
fn scrub_openapi_keys_at(path: &Path) -> Result<usize> {
    let Some(text) = read_json_text(path)? else {
        return Ok(0);
    };
    let mut value: serde_json::Value = match serde_json::from_str(&text) {
        Ok(value) => value,
        Err(error) => {
            log::warn!(
                "Manifest record is not valid JSON, skipping the OpenAPI key scrub: {error}"
            );
            return Ok(0);
        }
    };

    let mut scrubbed = 0usize;
    if let Some(instances) = value
        .get_mut("instances")
        .and_then(serde_json::Value::as_object_mut)
    {
        for instance in instances.values_mut() {
            if instance
                .as_object_mut()
                .is_some_and(|record| record.remove("openapi_key").is_some())
            {
                scrubbed += 1;
            }
        }
    }

    if scrubbed > 0 {
        write_json_atomic(path, &value)?;
        log::info!("Removed stored OpenAPI keys from {scrubbed} instance record(s)");
    }
    Ok(scrubbed)
}

/// One-time startup scrub for manifests saved before dashboard login replaced
/// the OpenAPI key, so the unused secret does not stay on disk.
pub fn scrub_openapi_keys() -> Result<usize> {
    let _guard = STORE_LOCK
        .lock()
        .unwrap_or_else(|poisoned| poisoned.into_inner());
    scrub_openapi_keys_at(&manifest_json_path())
}

/// Move one plaintext secret into the OS keychain. The JSON field is scrubbed
/// only after a keychain read-back returns the same value, so a keychain
/// failure never loses the secret.
fn migrate_secret_field(key: &str, value: &mut String) -> bool {
    if value.is_empty() {
        return false;
    }
    if !secrets::store_secret(key, value) {
        // The keychain problem is already logged once by the secrets module;
        // the plaintext value stays in place.
        return false;
    }
    if secrets::get_secret(key).as_deref() == Some(value.as_str()) {
        value.clear();
        true
    } else {
        log::warn!("OS keychain read-back did not match for {key}; keeping the plaintext value");
        false
    }
}

/// Persist a record whose secrets were just scrubbed. A write failure must not
/// break loading: the secrets are already safe in the keychain, the plaintext
/// stays on disk, and the migration retries on the next load.
fn persist_scrubbed_record<T: Serialize>(path: &Path, value: &T) {
    if let Err(error) = write_json_atomic(path, value) {
        log::warn!(
            "Failed to persist the scrubbed record {}: {}",
            log_redact::path_name(path),
            log_redact::redact_text(&error.to_string())
        );
    }
}

/// One-time migration of the plaintext proxy password into the OS keychain.
/// Cheap after the first run: with no plaintext field left, nothing is written.
fn migrate_config_secrets(config: &mut AppConfig, path: &Path) -> usize {
    if !migrate_secret_field(secrets::PROXY_PASSWORD_KEY, &mut config.proxy_password) {
        return 0;
    }
    persist_scrubbed_record(path, config);
    log::info!("Migrated the proxy password into the OS keychain");
    1
}

/// One-time migration of plaintext per-instance dashboard passwords into the
/// OS keychain, keyed by instance id. Idempotent and cheap once done.
fn migrate_manifest_secrets(manifest: &mut AppManifest, path: &Path) -> usize {
    let mut migrated = 0usize;
    for (id, instance) in manifest.instances.iter_mut() {
        let key = secrets::instance_dashboard_password_key(id);
        if migrate_secret_field(&key, &mut instance.dashboard_password) {
            migrated += 1;
        }
    }
    if migrated > 0 {
        persist_scrubbed_record(path, manifest);
        log::info!("Migrated {migrated} dashboard password(s) into the OS keychain");
    }
    migrated
}

fn load_or_init_config_value() -> Result<AppConfig> {
    let _guard = STORE_LOCK
        .lock()
        .unwrap_or_else(|poisoned| poisoned.into_inner());

    let path = config_json_path();
    let (mut config, loaded) =
        read_record_or_default(&path, "Config", "resetting to default value")?;
    if !loaded {
        return write_config_record(&path, config);
    }
    migrate_config_secrets(&mut config, &path);
    Ok(config)
}

fn load_or_init_manifest_value() -> Result<AppManifest> {
    let _guard = STORE_LOCK
        .lock()
        .unwrap_or_else(|poisoned| poisoned.into_inner());

    let path = manifest_json_path();
    let (mut manifest, loaded) =
        read_record_or_default(&path, "Manifest", "resetting to default value")?;
    if !loaded {
        write_json_atomic(&path, &manifest)?;
        return Ok(manifest);
    }
    migrate_manifest_secrets(&mut manifest, &path);
    Ok(manifest)
}

fn with_config_value_mut<F, R>(f: F) -> Result<R>
where
    F: FnOnce(&mut AppConfig) -> Result<R>,
{
    let _guard = STORE_LOCK
        .lock()
        .unwrap_or_else(|poisoned| poisoned.into_inner());

    let path = config_json_path();
    let (mut config, _) =
        read_record_or_default(&path, "Config", "replacing with default before update")?;
    migrate_config_secrets(&mut config, &path);

    let result = f(&mut config)?;
    write_json_atomic(&path, &config)?;

    Ok(result)
}

fn with_manifest_value_mut<F, R>(f: F) -> Result<R>
where
    F: FnOnce(&mut AppManifest) -> Result<R>,
{
    let _guard = STORE_LOCK
        .lock()
        .unwrap_or_else(|poisoned| poisoned.into_inner());

    let path = manifest_json_path();
    let (mut manifest, _) =
        read_record_or_default(&path, "Manifest", "replacing with default before update")?;
    migrate_manifest_secrets(&mut manifest, &path);

    let result = f(&mut manifest)?;
    write_json_atomic(&path, &manifest)?;

    Ok(result)
}

/// Execute a transactional read-modify-write operation on app config.
pub fn with_config_mut<F, T>(f: F) -> Result<T>
where
    F: FnOnce(&mut AppConfig) -> Result<T>,
{
    with_config_value_mut(f)
}

/// Execute a transactional read-modify-write operation on app manifest.
pub fn with_manifest_mut<F, T>(f: F) -> Result<T>
where
    F: FnOnce(&mut AppManifest) -> Result<T>,
{
    with_manifest_value_mut(f)
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct InstanceConfig {
    pub name: String,
    pub version: String,
    #[serde(default = "default_instance_host")]
    pub host: String,
    #[serde(default)]
    pub port: u16,
    #[serde(default)]
    pub created_at: String,
    #[serde(default = "default_true")]
    pub check_update_enabled: bool,
    /// `None` means "not customised yet", filled from the alert defaults.
    #[serde(default)]
    pub resource_alert_cpu_percent: Option<f32>,
    #[serde(default)]
    pub resource_alert_memory_bytes: Option<u64>,
    #[serde(default)]
    pub resource_alert_disk_bytes: Option<u64>,
    #[serde(default = "default_true")]
    pub resource_alert_enabled: bool,
    #[serde(default)]
    pub auto_restart_enabled: bool,
    #[serde(default = "default_auto_restart_max_retries")]
    pub auto_restart_max_retries: u32,
    #[serde(default = "default_auto_restart_notify")]
    pub auto_restart_notify: bool,
    /// AstrBot dashboard account used by the built-in chat. The credentials are
    /// exchanged for a JWT on demand and never reach the webview. The password
    /// is stored in the OS keychain (see `utils::secrets`); this field only
    /// carries legacy plaintext or the fallback while no keychain is usable.
    #[serde(default)]
    pub dashboard_username: String,
    #[serde(default)]
    pub dashboard_password: String,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq)]
pub struct InstalledVersion {
    pub version: String,
    pub zip_path: String,
}

/// Backup metadata stored in backup.toml
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct BackupMetadata {
    pub created_at: String,
    pub instance_name: String,
    pub instance_id: String,
    pub version: String,
    #[serde(default)]
    pub includes_venv: bool,
    #[serde(default = "default_true")]
    pub includes_data: bool,
    #[serde(default)]
    pub arch_target: String,
    #[serde(default)]
    pub auto_generated: bool,
    #[serde(default)]
    pub note: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct BackupInfo {
    pub filename: String,
    pub path: String,
    pub metadata: BackupMetadata,
    #[serde(default)]
    pub corrupted: bool,
    #[serde(default)]
    pub parse_error: Option<String>,
}

pub fn load_config() -> Result<Arc<AppConfig>> {
    let config = load_or_init_config_value()?;
    Ok(Arc::new(config))
}

pub fn load_manifest() -> Result<Arc<AppManifest>> {
    let manifest = load_or_init_manifest_value()?;
    Ok(Arc::new(manifest))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn manifest_written_before_auto_restart_fields_still_loads() -> Result<()> {
        let manifest: AppManifest = serde_json::from_str(
            r#"{"instances":{"id":{"name":"main","version":"v4.29.4"}},"installed_versions":[{"version":"v4.29.4","zip_path":"C:\\versions\\v4.29.4.zip"}],"tracked_instances_snapshot":[]}"#,
        )?;
        let instance = manifest.instances.get("id").ok_or_else(|| {
            AppError::other("manifest saved by an older build must keep its instances")
        })?;
        assert!(!instance.auto_restart_enabled);
        assert_eq!(instance.auto_restart_max_retries, 3);
        assert!(instance.auto_restart_notify);
        assert!(instance.resource_alert_enabled);
        assert_eq!(instance.resource_alert_cpu_percent, None);
        assert_eq!(instance.resource_alert_memory_bytes, None);
        assert_eq!(instance.resource_alert_disk_bytes, None);
        Ok(())
    }

    #[test]
    fn tray_style_tolerates_unknown_values() -> Result<()> {
        let menu: TrayStyle = serde_json::from_str(r#""native_menu""#)?;
        assert_eq!(menu, TrayStyle::NativeMenu);

        let panel: TrayStyle = serde_json::from_str(r#""panel""#)?;
        assert_eq!(panel, TrayStyle::Panel);

        // A value written by a newer build must not invalidate the whole
        // config record, which would then be reset to defaults.
        let unknown: TrayStyle = serde_json::from_str(r#""compact_cards""#)?;
        assert_eq!(unknown, TrayStyle::Panel);

        assert_eq!(
            serde_json::to_string(&TrayStyle::NativeMenu)?,
            r#""native_menu""#
        );
        Ok(())
    }

    #[test]
    fn app_config_without_tray_style_defaults_to_panel() -> Result<()> {
        let config: AppConfig = serde_json::from_str("{}")?;
        assert_eq!(config.tray_style, TrayStyle::Panel);
        Ok(())
    }

    #[test]
    fn launcher_update_preferences_default_to_auto_check_only() -> Result<()> {
        let config: AppConfig = serde_json::from_str("{}")?;
        assert!(config.auto_check_launcher_update);
        assert!(!config.auto_update_launcher);

        let stored: AppConfig = serde_json::from_str(
            r#"{"auto_check_launcher_update":false,"auto_update_launcher":true}"#,
        )?;
        assert!(!stored.auto_check_launcher_update);
        assert!(stored.auto_update_launcher);
        Ok(())
    }

    #[test]
    fn component_update_check_defaults_to_enabled_on_old_configs() -> Result<()> {
        // Configs written before the component update check existed must load
        // with the check enabled.
        let config: AppConfig = serde_json::from_str("{}")?;
        assert!(config.check_component_update);
        assert!(AppConfig::default().check_component_update);

        let stored: AppConfig = serde_json::from_str(r#"{"check_component_update":false}"#)?;
        assert!(!stored.check_component_update);
        Ok(())
    }

    #[test]
    fn tray_style_tolerates_malformed_values() -> Result<()> {
        // Null, numbers and objects must not fail deserialization: a failed
        // AppConfig parse makes classify_config_record treat the record as
        // corrupted and reset every other setting with it.
        for raw in ["null", "42", "{\"style\":\"panel\"}", "[]", "true"] {
            let style: TrayStyle = serde_json::from_str(raw)?;
            assert_eq!(style, TrayStyle::Panel, "raw value: {raw}");
        }
        Ok(())
    }

    #[test]
    fn app_config_keeps_other_fields_when_tray_style_is_malformed() -> Result<()> {
        let config: AppConfig = serde_json::from_str(
            r#"{
                "tray_style": {"unexpected": true},
                "github_proxy": "https://gh.example/",
                "close_to_tray": false,
                "tray_panel_height": 412.0
            }"#,
        )?;

        assert_eq!(config.tray_style, TrayStyle::Panel);
        assert_eq!(config.github_proxy, "https://gh.example/");
        assert!(!config.close_to_tray);
        assert_eq!(config.tray_panel_height, Some(412.0));

        let numeric: AppConfig =
            serde_json::from_str(r#"{"tray_style": 7, "github_proxy": "https://gh.example/"}"#)?;
        assert_eq!(numeric.tray_style, TrayStyle::Panel);
        assert_eq!(numeric.github_proxy, "https://gh.example/");
        Ok(())
    }

    #[test]
    fn tray_panel_height_defaults_to_none() -> Result<()> {
        let config: AppConfig = serde_json::from_str("{}")?;
        assert_eq!(config.tray_panel_height, None);
        assert_eq!(AppConfig::default().tray_panel_height, None);
        Ok(())
    }

    #[test]
    fn backup_metadata_applies_legacy_defaults() -> Result<()> {
        let metadata: BackupMetadata = toml::from_str(
            r#"
created_at = "2026-01-01T00:00:00Z"
instance_name = "Test"
instance_id = "inst1"
version = "v4.0.0"
"#,
        )?;

        assert!(!metadata.includes_venv);
        assert!(metadata.includes_data);
        assert!(metadata.arch_target.is_empty());
        assert!(!metadata.auto_generated);
        assert!(metadata.note.is_empty());
        Ok(())
    }

    #[test]
    fn backup_info_defaults_and_corrupted_marker_are_preserved() -> Result<()> {
        let info: BackupInfo = serde_json::from_str(
            r#"{
                "filename": "broken.zip",
                "path": "backups/broken.zip",
                "metadata": {
                    "created_at": "",
                    "instance_name": "（损坏备份）",
                    "instance_id": "",
                    "version": ""
                }
            }"#,
        )?;

        assert!(!info.corrupted);
        assert!(info.parse_error.is_none());
        assert_eq!(info.metadata.instance_name, "（损坏备份）");
        assert!(info.metadata.includes_data);

        let corrupted: BackupInfo = serde_json::from_str(
            r#"{
                "filename": "broken.zip",
                "path": "backups/broken.zip",
                "metadata": {
                    "created_at": "",
                    "instance_name": "（损坏备份）",
                    "instance_id": "",
                    "version": ""
                },
                "corrupted": true,
                "parse_error": "invalid backup.toml"
            }"#,
        )?;

        assert!(corrupted.corrupted);
        assert_eq!(
            corrupted.parse_error.as_deref(),
            Some("invalid backup.toml")
        );
        Ok(())
    }

    #[test]
    fn backup_metadata_round_trip_preserves_all_fields() -> Result<()> {
        let metadata = BackupMetadata {
            created_at: "2026-01-01T00:00:00Z".to_string(),
            instance_name: "Test".to_string(),
            instance_id: "inst1".to_string(),
            version: "v4.0.0".to_string(),
            includes_venv: true,
            includes_data: false,
            arch_target: "x86_64-pc-windows-msvc".to_string(),
            auto_generated: true,
            note: "升级前备份".to_string(),
        };

        let decoded: BackupMetadata = toml::from_str(&toml::to_string(&metadata)?)?;

        assert_eq!(decoded.created_at, metadata.created_at);
        assert_eq!(decoded.instance_name, metadata.instance_name);
        assert_eq!(decoded.instance_id, metadata.instance_id);
        assert_eq!(decoded.version, metadata.version);
        assert_eq!(decoded.includes_venv, metadata.includes_venv);
        assert_eq!(decoded.includes_data, metadata.includes_data);
        assert_eq!(decoded.arch_target, metadata.arch_target);
        assert_eq!(decoded.auto_generated, metadata.auto_generated);
        assert_eq!(decoded.note, metadata.note);
        Ok(())
    }

    #[test]
    fn dashboard_credentials_default_to_empty_and_round_trip() -> Result<()> {
        // Manifests saved before these fields existed must keep loading. A
        // non-empty plaintext password is legacy input: the load path migrates
        // it into the OS keychain and scrubs the field (see the migration
        // tests below), so the field itself must keep (de)serializing.
        let manifest: AppManifest =
            serde_json::from_str(r#"{"instances":{"id":{"name":"main","version":"v4.29.4"}}}"#)?;
        let instance = manifest
            .instances
            .get("id")
            .ok_or_else(|| AppError::other("instance missing"))?;
        assert_eq!(instance.dashboard_username, "");
        assert_eq!(instance.dashboard_password, "");

        let stored: AppManifest = serde_json::from_str(
            r#"{"instances":{"id":{"name":"main","version":"v4.29.4","dashboard_username":"admin","dashboard_password":"p@ss"}}}"#,
        )?;
        let encoded = serde_json::to_string(&stored)?;
        let decoded: AppManifest = serde_json::from_str(&encoded)?;
        let instance = decoded
            .instances
            .get("id")
            .ok_or_else(|| AppError::other("instance missing"))?;
        assert_eq!(instance.dashboard_username, "admin");
        assert_eq!(instance.dashboard_password, "p@ss");
        Ok(())
    }

    struct ScrubDir(std::path::PathBuf);

    impl ScrubDir {
        fn new(label: &str) -> Result<Self> {
            let path = std::env::temp_dir().join(format!(
                "astrbot-launcher-manifest-scrub-{}-{}",
                label,
                uuid::Uuid::new_v4()
            ));
            fs::create_dir_all(&path)?;
            Ok(Self(path))
        }

        fn file(&self, label: &str) -> std::path::PathBuf {
            self.0.join(format!("{label}.json"))
        }
    }

    impl Drop for ScrubDir {
        fn drop(&mut self) {
            let _ = fs::remove_dir_all(&self.0);
        }
    }

    #[test]
    fn openapi_key_scrub_removes_stale_secrets_and_keeps_other_fields() -> Result<()> {
        let dir = ScrubDir::new("strip")?;
        let path = dir.file("manifest");
        fs::write(
            &path,
            r#"{"instances":{
                "a":{"name":"main","version":"v4.29.4","openapi_key":"abk_a","dashboard_username":"admin"},
                "b":{"name":"alt","version":"v4.30.0","openapi_key":"abk_b","dashboard_password":"p"}
            },"installed_versions":[],"tracked_instances_snapshot":["a"]}"#,
        )?;

        assert_eq!(scrub_openapi_keys_at(&path)?, 2);

        let rewritten: serde_json::Value = serde_json::from_str(&fs::read_to_string(&path)?)?;
        let instances = rewritten
            .get("instances")
            .and_then(serde_json::Value::as_object)
            .ok_or_else(|| AppError::other("instances missing"))?;
        for instance in instances.values() {
            assert!(instance.get("openapi_key").is_none(), "stale key survived");
        }
        assert_eq!(instances["a"]["name"], "main");
        assert_eq!(instances["a"]["dashboard_username"], "admin");
        assert_eq!(instances["b"]["dashboard_password"], "p");
        assert_eq!(
            rewritten["tracked_instances_snapshot"],
            serde_json::json!(["a"])
        );
        Ok(())
    }

    #[test]
    fn openapi_key_scrub_leaves_clean_manifests_untouched() -> Result<()> {
        let dir = ScrubDir::new("clean")?;
        let path = dir.file("manifest");
        let original = r#"{"instances":{"a":{"name":"main","version":"v4.29.4"}}}"#;
        fs::write(&path, original)?;

        assert_eq!(scrub_openapi_keys_at(&path)?, 0);
        assert_eq!(fs::read_to_string(&path)?, original);
        Ok(())
    }

    #[test]
    fn cleared_proxy_password_stays_cleared_after_keychain_recovers() -> Result<()> {
        use crate::utils::proxy::parse_configured_proxy_settings;

        let store = secrets::test_support::use_mock_store();
        let mut config: AppConfig = serde_json::from_str(
            r#"{"proxy_url":"http://old-proxy:7890","proxy_username":"user"}"#,
        )?;
        assert!(secrets::store_secret(
            secrets::PROXY_PASSWORD_KEY,
            "old-password"
        ));
        assert_eq!(config.effective_proxy_password(), "old-password");

        store.set_fail_mode(Some(secrets::test_support::FailMode::All));
        config.proxy_url = "http://replacement-proxy:7890".to_string();
        config.set_proxy_password(String::new());
        let saved = serde_json::to_string(&config)?;

        store.set_fail_mode(None);
        assert_eq!(
            secrets::get_secret(secrets::PROXY_PASSWORD_KEY).as_deref(),
            Some("old-password")
        );

        let mut reloaded: AppConfig = serde_json::from_str(&saved)?;
        let settings = parse_configured_proxy_settings(&reloaded)?
            .ok_or_else(|| AppError::config("expected replacement proxy settings"))?;
        assert_eq!(
            settings.https_proxy.as_deref(),
            Some("http://user@replacement-proxy:7890/")
        );

        reloaded.set_proxy_password("new-password".to_string());
        assert_eq!(reloaded.effective_proxy_password(), "new-password");
        Ok(())
    }

    #[test]
    fn proxy_password_migrates_into_the_keychain_and_scrubs_the_record() -> Result<()> {
        secrets::test_support::use_mock_store();
        let dir = ScrubDir::new("config-migrate")?;
        let path = dir.file("config");
        fs::write(
            &path,
            r#"{"proxy_url":"http://proxy:7890","proxy_password":"p@ss"}"#,
        )?;

        let mut config: AppConfig = serde_json::from_str(&fs::read_to_string(&path)?)?;
        assert_eq!(migrate_config_secrets(&mut config, &path), 1);
        assert_eq!(config.proxy_password, "");
        assert_eq!(
            secrets::get_secret(secrets::PROXY_PASSWORD_KEY).as_deref(),
            Some("p@ss")
        );

        let on_disk: AppConfig = serde_json::from_str(&fs::read_to_string(&path)?)?;
        assert_eq!(on_disk.proxy_password, "");
        assert_eq!(on_disk.proxy_url, "http://proxy:7890");

        // Idempotent: nothing left to migrate and the record stays untouched.
        let before = fs::read_to_string(&path)?;
        assert_eq!(migrate_config_secrets(&mut config, &path), 0);
        assert_eq!(fs::read_to_string(&path)?, before);
        Ok(())
    }

    #[test]
    fn manifest_passwords_migrate_into_the_keychain() -> Result<()> {
        secrets::test_support::use_mock_store();
        let dir = ScrubDir::new("manifest-migrate")?;
        let path = dir.file("manifest");
        fs::write(
            &path,
            r#"{"instances":{
                "a":{"name":"main","version":"v4.29.4","dashboard_username":"admin","dashboard_password":"pw-a"},
                "b":{"name":"alt","version":"v4.30.0","dashboard_password":"pw-b"},
                "c":{"name":"clean","version":"v4.30.0"}
            },"installed_versions":[],"tracked_instances_snapshot":[]}"#,
        )?;

        let mut manifest: AppManifest = serde_json::from_str(&fs::read_to_string(&path)?)?;
        assert_eq!(migrate_manifest_secrets(&mut manifest, &path), 2);
        assert!(manifest
            .instances
            .values()
            .all(|instance| instance.dashboard_password.is_empty()));
        assert_eq!(
            secrets::get_secret(&secrets::instance_dashboard_password_key("a")).as_deref(),
            Some("pw-a")
        );
        assert_eq!(
            secrets::get_secret(&secrets::instance_dashboard_password_key("b")).as_deref(),
            Some("pw-b")
        );

        let on_disk: AppManifest = serde_json::from_str(&fs::read_to_string(&path)?)?;
        assert!(on_disk
            .instances
            .values()
            .all(|instance| instance.dashboard_password.is_empty()));
        assert_eq!(on_disk.instances["a"].dashboard_username, "admin");

        // Idempotent: a second run migrates nothing and writes nothing.
        let before = fs::read_to_string(&path)?;
        assert_eq!(migrate_manifest_secrets(&mut manifest, &path), 0);
        assert_eq!(fs::read_to_string(&path)?, before);
        Ok(())
    }

    #[test]
    fn failed_keychain_verification_keeps_the_plaintext() -> Result<()> {
        let store = secrets::test_support::use_mock_store();
        store.set_fail_mode(Some(secrets::test_support::FailMode::Reads));
        let dir = ScrubDir::new("config-verify-fail")?;
        let path = dir.file("config");
        let original = r#"{"proxy_password":"keep-me"}"#;
        fs::write(&path, original)?;

        let mut config: AppConfig = serde_json::from_str(&fs::read_to_string(&path)?)?;
        assert_eq!(migrate_config_secrets(&mut config, &path), 0);
        assert_eq!(config.proxy_password, "keep-me");
        assert_eq!(fs::read_to_string(&path)?, original);
        Ok(())
    }

    #[test]
    fn an_unavailable_keychain_keeps_plaintext_and_resolution_still_works() -> Result<()> {
        let store = secrets::test_support::use_mock_store();
        store.set_fail_mode(Some(secrets::test_support::FailMode::All));
        let dir = ScrubDir::new("config-no-keychain")?;
        let path = dir.file("config");
        let original = r#"{"proxy_password":"p@ss"}"#;
        fs::write(&path, original)?;

        let mut config: AppConfig = serde_json::from_str(&fs::read_to_string(&path)?)?;
        assert_eq!(migrate_config_secrets(&mut config, &path), 0);
        assert_eq!(config.proxy_password, "p@ss");
        assert_eq!(fs::read_to_string(&path)?, original);

        // The plaintext fallback keeps proxy auth and the settings form working.
        assert_eq!(
            secrets::resolve_secret(secrets::PROXY_PASSWORD_KEY, &config.proxy_password),
            "p@ss"
        );
        Ok(())
    }

    #[test]
    fn network_source_fields_default_to_empty() -> Result<()> {
        let config: AppConfig = serde_json::from_str("{}")?;
        assert!(config.python_mirror.is_empty());
        assert!(config.uv_mirror.is_empty());
        assert!(!config.allow_local_dns_probe);
        Ok(())
    }

    #[test]
    fn language_preference_defaults_to_system() -> Result<()> {
        let config: AppConfig = serde_json::from_str("{}")?;
        assert_eq!(config.language_preference, LanguagePreference::System);
        Ok(())
    }

    #[test]
    fn notification_switches_default_to_enabled_on_old_configs() -> Result<()> {
        // Configs written before the notification switches existed must load
        // with every switch on.
        let config: AppConfig = serde_json::from_str("{}")?;
        assert!(config.notifications_enabled);
        assert!(config.notification_alerts_enabled);
        assert!(config.notification_completions_enabled);
        assert!(AppConfig::default().notifications_enabled);

        let stored: AppConfig = serde_json::from_str(
            r#"{"notifications_enabled":false,"notification_alerts_enabled":false,"notification_completions_enabled":false}"#,
        )?;
        assert!(!stored.notifications_enabled);
        assert!(!stored.notification_alerts_enabled);
        assert!(!stored.notification_completions_enabled);
        Ok(())
    }

    #[test]
    fn language_preference_round_trips_exact_tags() -> Result<()> {
        let cases = [
            (LanguagePreference::System, "system"),
            (LanguagePreference::ZhCn, "zh-CN"),
            (LanguagePreference::EnUs, "en-US"),
            (LanguagePreference::RuRu, "ru-RU"),
            (LanguagePreference::JaJp, "ja-JP"),
        ];

        for (preference, tag) in cases {
            let encoded = serde_json::to_string(&preference)?;
            assert_eq!(encoded, format!("\"{tag}\""));
            let decoded: LanguagePreference = serde_json::from_str(&encoded)?;
            assert_eq!(decoded, preference);
        }
        Ok(())
    }
}
