//! Instance CRUD operations.

use tauri::{AppHandle, Manager as _};

use super::deploy::{
    deploy_instance_core_with_version, emit_progress, ensure_webui_for_version_after_restore,
};
use super::types::{CmdConfig, InstanceStatus, ProgressMessage};
use crate::backup::{create_backup, find_pending_auto_backup, restore_data_to_instance};
use crate::config::{
    load_manifest, with_manifest_mut, AppManifest, InstanceConfig, DEFAULT_INSTANCE_HOST,
};
use crate::error::{AppError, Result};
use crate::i18n::current_locale;
use crate::network::dashboard_chat::DashboardAuthState;
use crate::process::{InstanceRuntimeInfo, InstanceState, ProcessManager};
use crate::utils::log_redact;
use crate::utils::paths::{get_instance_core_dir, get_instance_dir, get_instance_venv_dir};
use crate::utils::secrets;
use crate::utils::validation::{validate_instance_id, INSTANCE_ID_ALPHABET, INSTANCE_ID_LENGTH};

fn ensure_version_installed(manifest: &AppManifest, version: &str) -> Result<()> {
    if manifest
        .installed_versions
        .iter()
        .any(|installed| installed.version == version)
    {
        Ok(())
    } else {
        Err(AppError::version_not_found(version))
    }
}

/// `None` keeps the stored value, an empty value clears that field, and any
/// other value replaces it. The username is trimmed (it is a login name); the
/// password is kept byte-for-byte because leading/trailing spaces can be part
/// of it. Passwords are written to the OS keychain and the manifest field is
/// left empty; only while no keychain is usable does the manifest keep the
/// plaintext fallback.
fn apply_dashboard_credentials(
    instance_id: &str,
    instance: &mut InstanceConfig,
    username: Option<&str>,
    password: Option<&str>,
) {
    if let Some(username) = username {
        instance.dashboard_username = username.trim().to_string();
    }
    if let Some(password) = password {
        let key = secrets::instance_dashboard_password_key(instance_id);
        if password.is_empty() {
            secrets::delete_secret(&key);
            instance.dashboard_password.clear();
        } else if secrets::store_secret(&key, password) {
            instance.dashboard_password.clear();
        } else {
            instance.dashboard_password = password.to_string();
        }
    }
}

#[allow(clippy::too_many_arguments)]
fn update_instance_config(
    instance_id: &str,
    name: Option<&str>,
    version: Option<&str>,
    host: Option<&str>,
    port: Option<u16>,
    check_update_enabled: Option<bool>,
    auto_restart_enabled: Option<bool>,
    auto_restart_max_retries: Option<u32>,
    auto_restart_notify: Option<bool>,
    dashboard_username: Option<&str>,
    dashboard_password: Option<&str>,
    app_handle: &AppHandle,
) -> Result<()> {
    let id = instance_id.to_string();
    let name_owned = name.map(ToOwned::to_owned);
    let version_owned = version.map(ToOwned::to_owned);
    let host_owned = host.map(normalize_instance_host);

    let auth_changed = with_manifest_mut(move |manifest| {
        let instance = manifest
            .instances
            .get_mut(&id)
            .ok_or_else(|| AppError::instance_not_found(&id))?;

        let auth_changed = host_owned
            .as_ref()
            .is_some_and(|host| *host != instance.host)
            || port.is_some_and(|port| port != instance.port)
            || dashboard_username
                .is_some_and(|username| username.trim() != instance.dashboard_username)
            || dashboard_password.is_some();

        if let Some(ref n) = name_owned {
            instance.name = n.clone();
        }
        if let Some(ref v) = version_owned {
            instance.version = v.clone();
        }
        if let Some(ref h) = host_owned {
            instance.host = h.clone();
        }
        if let Some(p) = port {
            instance.port = p;
        }
        if let Some(c) = check_update_enabled {
            instance.check_update_enabled = c;
        }
        if let Some(v) = auto_restart_enabled {
            instance.auto_restart_enabled = v;
        }
        if let Some(v) = auto_restart_max_retries {
            instance.auto_restart_max_retries = v.clamp(1, 20);
        }
        if let Some(v) = auto_restart_notify {
            instance.auto_restart_notify = v;
        }
        apply_dashboard_credentials(&id, instance, dashboard_username, dashboard_password);
        Ok(auth_changed)
    })?;
    if auth_changed {
        app_handle
            .state::<DashboardAuthState>()
            .invalidate(instance_id);
    }
    Ok(())
}

pub(super) fn normalize_instance_host(host: &str) -> String {
    let host = host.trim();
    if host.is_empty() {
        DEFAULT_INSTANCE_HOST.to_string()
    } else {
        host.to_string()
    }
}

pub(super) fn is_dashboard_enabled(instance_id: &str) -> bool {
    if validate_instance_id(instance_id).is_err() {
        return false;
    }

    let core_dir = get_instance_core_dir(instance_id);
    let config_path = core_dir.join("data").join("cmd_config.json");

    if !config_path.exists() {
        return true;
    }

    match std::fs::read_to_string(&config_path) {
        Ok(content) => {
            let content = content.trim_start_matches('\u{feff}');
            match serde_json::from_str::<CmdConfig>(content) {
                Ok(config) => matches!(
                    config.dashboard.and_then(|dashboard| dashboard.enable),
                    Some(true)
                ),
                Err(e) => {
                    log::warn!(
                        "Failed to parse cmd_config.json for instance {}: {}, defaulting dashboard to disabled",
                        instance_id, e
                    );
                    false
                }
            }
        }
        Err(e) => {
            log::warn!(
                "Failed to read cmd_config.json for instance {}: {}, defaulting dashboard to disabled",
                instance_id, e
            );
            false
        }
    }
}

/// Create a new instance.
pub fn create_instance(name: &str, version: &str, port: u16) -> Result<()> {
    log::info!("Creating instance '{}' with version {}", name, version);
    let manifest = load_manifest()?;
    ensure_version_installed(&manifest, version)?;

    let use_short_instance_id = crate::config::load_config()?.use_short_instance_id;
    let name = name.to_string();
    let version = version.to_string();
    with_manifest_mut(move |manifest| {
        ensure_version_installed(manifest, &version)?;

        let instances_dir = crate::utils::paths::get_data_dir().join("instances");
        std::fs::create_dir_all(&instances_dir)
            .map_err(|e| AppError::io(format!("Failed to create instances dir: {}", e)))?;
        // Check both manifest entries and orphan directories. Exclusive creation
        // also prevents reusing an existing directory on Windows.
        let key = loop {
            let id = if use_short_instance_id {
                nanoid::nanoid!(INSTANCE_ID_LENGTH, &INSTANCE_ID_ALPHABET)
            } else {
                uuid::Uuid::new_v4().to_string()
            };
            if manifest.instances.contains_key(&id) {
                continue;
            }
            match std::fs::create_dir(instances_dir.join(&id)) {
                Ok(()) => break id,
                Err(e) if e.kind() == std::io::ErrorKind::AlreadyExists => {}
                Err(e) => {
                    return Err(AppError::io(format!(
                        "Failed to create instance dir: {}",
                        e
                    )));
                }
            }
        };
        let defaults = crate::process::ResourceAlertThreshold::default();
        let instance = InstanceConfig {
            name,
            version,
            host: DEFAULT_INSTANCE_HOST.to_string(),
            port,
            created_at: chrono::Utc::now().to_rfc3339(),
            check_update_enabled: true,
            resource_alert_cpu_percent: Some(defaults.cpu_percent),
            resource_alert_memory_bytes: Some(defaults.memory_bytes),
            resource_alert_disk_bytes: Some(defaults.disk_bytes),
            resource_alert_enabled: defaults.enabled,
            auto_restart_enabled: false,
            auto_restart_max_retries: 3,
            auto_restart_notify: true,
            dashboard_username: String::new(),
            dashboard_password: String::new(),
        };

        manifest.instances.insert(key, instance);
        Ok(())
    })
}

/// Delete an instance. Caller must ensure the instance is not running
/// (e.g. by acquiring a guard).
pub fn delete_instance(instance_id: &str) -> Result<()> {
    validate_instance_id(instance_id)?;
    log::info!("Deleting instance {}", instance_id);

    with_manifest_mut(|manifest| {
        manifest
            .instances
            .remove(instance_id)
            .ok_or_else(|| AppError::instance_not_found(instance_id))?;
        Ok(())
    })?;

    delete_instance_secrets(instance_id);

    let instance_dir = get_instance_dir(instance_id);
    if instance_dir.exists() {
        if let Err(e) = std::fs::remove_dir_all(&instance_dir) {
            log::warn!(
                "Failed to remove instance directory {}: {}",
                log_redact::path_name(&instance_dir),
                e
            );
        }
    }

    Ok(())
}

/// Remove every keychain entry owned by an instance. Best-effort: a keychain
/// failure must not block instance deletion.
fn delete_instance_secrets(instance_id: &str) {
    secrets::delete_secret(&secrets::instance_dashboard_password_key(instance_id));
}

/// Update an instance's name, port, or version.
/// If version changes, performs the full upgrade/downgrade pipeline:
/// backup → clear → deploy → restore data → update config → cleanup → done.
/// Does NOT auto-start the instance.
#[allow(clippy::too_many_arguments)]
pub async fn update_instance(
    instance_id: &str,
    name: Option<&str>,
    version: Option<&str>,
    host: Option<&str>,
    port: Option<u16>,
    check_update_enabled: Option<bool>,
    auto_restart_enabled: Option<bool>,
    auto_restart_max_retries: Option<u32>,
    auto_restart_notify: Option<bool>,
    dashboard_username: Option<&str>,
    dashboard_password: Option<&str>,
    app_handle: &AppHandle,
) -> Result<()> {
    validate_instance_id(instance_id)?;

    // Determine whether this is a version change
    let new_version = {
        let manifest = load_manifest()?;
        let instance = manifest
            .instances
            .get(instance_id)
            .ok_or_else(|| AppError::instance_not_found(instance_id))?;
        if let Some(v) = version {
            if instance.version != v {
                ensure_version_installed(&manifest, v)?;
                Some(v.to_string())
            } else {
                None
            }
        } else {
            None
        }
    };

    let pending_auto_backup = if new_version.is_some() {
        find_pending_auto_backup(instance_id)?
    } else {
        None
    };
    if let Some(pending_auto_backup) = pending_auto_backup {
        return Err(AppError::backup(
            current_locale().pending_auto_backup_update(
                &pending_auto_backup.filename,
                &pending_auto_backup.path,
            ),
        ));
    }

    if let Some(ref new_version) = new_version {
        log::info!(
            "Updating instance {} to version {}",
            instance_id,
            new_version
        );
        // Version change

        let core_dir = get_instance_core_dir(instance_id);

        // Backup
        emit_progress(
            app_handle,
            instance_id,
            "backup",
            ProgressMessage::BackingUpData,
            5,
        )?;
        let backup_path = if core_dir.join("data").exists() {
            Some(create_backup(instance_id, true, None)?)
        } else {
            None
        };
        emit_progress(
            app_handle,
            instance_id,
            "backup",
            ProgressMessage::DataBackupDone,
            10,
        )?;

        // Clear core_dir and venv_dir
        let venv_dir = get_instance_venv_dir(instance_id);
        tokio::task::spawn_blocking(move || {
            if core_dir.exists() {
                std::fs::remove_dir_all(&core_dir).map_err(|e| {
                    AppError::io(format!(
                        "Failed to remove core directory {}: {}",
                        log_redact::path_name(&core_dir),
                        e
                    ))
                })?;
            }
            if venv_dir.exists() {
                std::fs::remove_dir_all(&venv_dir).map_err(|e| {
                    AppError::io(format!(
                        "Failed to remove venv directory {}: {}",
                        log_redact::path_name(&venv_dir),
                        e
                    ))
                })?;
            }
            Ok::<(), AppError>(())
        })
        .await
        .map_err(|error| {
            AppError::io(format!("Failed to clean instance directories: {}", error))
        })??;

        // Deploy(internally emits extract 10-30%, venv 40-50%, deps 60-90%)
        deploy_instance_core_with_version(instance_id, new_version, app_handle).await?;

        // Restore data from backup
        if let Some(ref bp) = backup_path {
            emit_progress(
                app_handle,
                instance_id,
                "restore",
                ProgressMessage::RestoringData,
                92,
            )?;
            restore_data_to_instance(bp, instance_id).map_err(|err| {
                AppError::backup(current_locale().auto_backup_restore_failed(bp, &err.to_string()))
            })?;
            emit_progress(
                app_handle,
                instance_id,
                "restore",
                ProgressMessage::DataRestored,
                95,
            )?;
        }

        ensure_webui_for_version_after_restore(instance_id, new_version, app_handle).await?;

        // Update config(version + optional name/port) after the operation completes successfully.
        // This prevents "config says new version" while the deployment hasn't fully finished.
        update_instance_config(
            instance_id,
            name,
            Some(new_version.as_str()),
            host,
            port,
            check_update_enabled,
            auto_restart_enabled,
            auto_restart_max_retries,
            auto_restart_notify,
            dashboard_username,
            dashboard_password,
            app_handle,
        )?;

        emit_progress(
            app_handle,
            instance_id,
            "done",
            ProgressMessage::UpdateDone,
            100,
        )?;
        Ok(())
    } else {
        // No version change
        update_instance_config(
            instance_id,
            name,
            version,
            host,
            port,
            check_update_enabled,
            auto_restart_enabled,
            auto_restart_max_retries,
            auto_restart_notify,
            dashboard_username,
            dashboard_password,
            app_handle,
        )
    }
}

/// List all instances with their running status.
pub fn list_instances(
    process_manager: &ProcessManager,
    manifest: &AppManifest,
) -> Vec<InstanceStatus> {
    let runtime_info = process_manager.get_runtime_info();
    let restart_info = process_manager.get_restart_info();

    let mut instances: Vec<InstanceStatus> = manifest
        .instances
        .iter()
        .map(|(id, inst)| {
            let (state, port, dashboard_enabled, started_at_ms) = match runtime_info.get(id) {
                Some(InstanceRuntimeInfo::Starting) => (
                    InstanceState::Starting,
                    inst.port,
                    is_dashboard_enabled(id),
                    None,
                ),
                Some(InstanceRuntimeInfo::Live {
                    port,
                    dashboard_enabled,
                    started_at_ms,
                }) => (
                    InstanceState::Running,
                    *port,
                    *dashboard_enabled,
                    *started_at_ms,
                ),
                Some(InstanceRuntimeInfo::Stopping {
                    port,
                    dashboard_enabled,
                    started_at_ms,
                }) => (
                    InstanceState::Stopping,
                    *port,
                    *dashboard_enabled,
                    *started_at_ms,
                ),
                None => (
                    InstanceState::Stopped,
                    inst.port,
                    is_dashboard_enabled(id),
                    None,
                ),
            };

            let pid_tracker_not_available = !dashboard_enabled && std::env::consts::OS == "windows";
            let (last_exit_reason, restart_attempts, restarts_completed) = restart_info
                .get(id)
                .cloned()
                .unwrap_or_else(|| (String::new(), 0, 0));

            InstanceStatus {
                id: id.clone(),
                name: inst.name.clone(),
                state,
                port,
                version: inst.version.clone(),
                dashboard_enabled,
                pid_tracker_not_available,
                configured_host: normalize_instance_host(&inst.host),
                configured_port: inst.port,
                check_update_enabled: inst.check_update_enabled,
                auto_restart_enabled: inst.auto_restart_enabled,
                auto_restart_max_retries: inst.auto_restart_max_retries.max(1),
                auto_restart_notify: inst.auto_restart_notify,
                dashboard_credentials_configured: !inst.dashboard_username.trim().is_empty()
                    && secrets::has_secret(
                        &secrets::instance_dashboard_password_key(id),
                        &inst.dashboard_password,
                    ),
                last_exit_reason,
                restart_attempts,
                restarts_completed,
                started_at_ms,
            }
        })
        .collect();

    instances.sort_by_cached_key(|a| a.id.clone());
    instances
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::process::ResourceAlertThreshold;

    fn instance(username: &str, password: &str) -> InstanceConfig {
        let defaults = ResourceAlertThreshold::default();
        InstanceConfig {
            name: "main".to_string(),
            version: "v4.29.4".to_string(),
            host: DEFAULT_INSTANCE_HOST.to_string(),
            port: 0,
            created_at: String::new(),
            check_update_enabled: true,
            resource_alert_cpu_percent: Some(defaults.cpu_percent),
            resource_alert_memory_bytes: Some(defaults.memory_bytes),
            resource_alert_disk_bytes: Some(defaults.disk_bytes),
            resource_alert_enabled: defaults.enabled,
            auto_restart_enabled: false,
            auto_restart_max_retries: 3,
            auto_restart_notify: true,
            dashboard_username: username.to_string(),
            dashboard_password: password.to_string(),
        }
    }

    #[test]
    fn absent_credentials_keep_the_stored_values() {
        let mut config = instance("admin", "saved");
        apply_dashboard_credentials("inst", &mut config, None, None);
        assert_eq!(config.dashboard_username, "admin");
        assert_eq!(config.dashboard_password, "saved");
    }

    #[test]
    fn empty_credentials_clear_only_the_given_field() {
        secrets::test_support::use_mock_store();

        let mut config = instance("admin", "saved");
        apply_dashboard_credentials("inst", &mut config, Some(""), None);
        assert_eq!(config.dashboard_username, "");
        assert_eq!(config.dashboard_password, "saved");

        let mut config = instance("admin", "saved");
        apply_dashboard_credentials("inst", &mut config, None, Some(""));
        assert_eq!(config.dashboard_username, "admin");
        assert_eq!(config.dashboard_password, "");
    }

    #[test]
    fn username_is_trimmed_but_password_is_kept_verbatim() {
        secrets::test_support::use_mock_store();

        let mut config = instance("", "");
        apply_dashboard_credentials("inst", &mut config, Some("  admin  "), Some("  p@ss  "));
        assert_eq!(config.dashboard_username, "admin");
        // The password moved into the keychain byte-for-byte; the manifest
        // field stays empty.
        assert_eq!(config.dashboard_password, "");
        assert_eq!(
            secrets::get_secret(&secrets::instance_dashboard_password_key("inst")).as_deref(),
            Some("  p@ss  ")
        );
    }

    #[test]
    fn clearing_a_password_deletes_the_keychain_entry() {
        secrets::test_support::use_mock_store();

        let mut config = instance("admin", "");
        apply_dashboard_credentials("inst", &mut config, None, Some("pw"));
        let key = secrets::instance_dashboard_password_key("inst");
        assert!(secrets::get_secret(&key).is_some());

        apply_dashboard_credentials("inst", &mut config, None, Some(""));
        assert_eq!(secrets::get_secret(&key), None);
        assert_eq!(config.dashboard_password, "");
    }

    #[test]
    fn deleting_an_instance_removes_its_keychain_entry() {
        secrets::test_support::use_mock_store();

        let mut config = instance("admin", "");
        apply_dashboard_credentials("inst", &mut config, None, Some("pw"));
        let key = secrets::instance_dashboard_password_key("inst");
        assert!(secrets::get_secret(&key).is_some());

        delete_instance_secrets("inst");
        assert_eq!(secrets::get_secret(&key), None);
    }

    #[test]
    fn without_a_keychain_the_password_stays_in_the_manifest() {
        let store = secrets::test_support::use_mock_store();
        store.set_fail_mode(Some(secrets::test_support::FailMode::All));

        let mut config = instance("admin", "");
        apply_dashboard_credentials("inst", &mut config, None, Some("pw"));
        assert_eq!(config.dashboard_password, "pw");
    }
}
