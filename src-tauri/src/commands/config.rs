use super::AppState;
use crate::component;
use crate::config::{
    load_config, with_config_mut, AppConfig, LanguagePreference, ReduceMotionPreference,
    ThemePreference, TrayStyle,
};
use crate::error::{AppError, Result};
use crate::github;
use crate::i18n::current_locale;
use crate::network_config::{self, NetworkSourceKind};
use crate::platform;
use crate::utils::index_url::normalize_default_index;
use crate::utils::net::{
    build_http_client_with_proxy, check_url, probe_endpoint, probe_pypi, ProbeResult, ProbeStage,
};
use crate::utils::proxy::{
    build_single_url_proxy_settings, ProxyFields, ProxySource, DEFAULT_NO_PROXY_VALUE,
};
use tauri::{AppHandle, Emitter as _, State};

// === Config ===

#[tauri::command]
pub fn is_linux() -> bool {
    platform::is_linux()
}

#[tauri::command]
pub async fn save_github_proxy(github_proxy: String, state: State<'_, AppState>) -> Result<()> {
    let github_proxy = github_proxy.trim().to_string();

    // An empty value means "use github.com directly". Testing the default
    // source here would trap users behind an unreachable network or a broken
    // mirror they are trying to remove, so only custom proxies are tested.
    if !github_proxy.is_empty() {
        let url = github::build_api_url(&github_proxy);
        let client = state.client();
        check_url(&client, &url).await?;
    }

    with_config_mut(move |config| {
        config.github_proxy = github_proxy;
        Ok(())
    })
}

struct ProxyPasswordResolution {
    fields: ProxyFields,
    preserve_password: bool,
}

fn resolve_proxy_password(
    stored_config: &AppConfig,
    stored_password: &str,
    proxy_url: String,
    proxy_port: String,
    proxy_username: String,
    proxy_password: String,
    clear_proxy_password: bool,
) -> ProxyPasswordResolution {
    let stored_endpoint = ProxyFields::new(
        stored_config.proxy_url.clone(),
        stored_config.proxy_port.clone(),
        stored_config.proxy_username.clone(),
        String::new(),
    );
    let mut fields = ProxyFields::new(proxy_url, proxy_port, proxy_username, proxy_password);
    let same_endpoint = fields.url == stored_endpoint.url
        && fields.port == stored_endpoint.port
        && fields.username == stored_endpoint.username;
    let preserve_password = !clear_proxy_password && fields.password.is_empty() && same_endpoint;
    if clear_proxy_password {
        fields.password.clear();
    } else if preserve_password {
        fields.password = stored_password.trim().to_string();
    }
    ProxyPasswordResolution {
        fields,
        preserve_password,
    }
}

#[tauri::command]
pub async fn save_proxy(
    proxy_url: String,
    proxy_port: String,
    proxy_username: String,
    proxy_password: String,
    clear_proxy_password: Option<bool>,
    state: State<'_, AppState>,
) -> Result<()> {
    let clear_proxy_password = clear_proxy_password.unwrap_or(false);
    let stored_config = load_config()?;
    let stored_password = stored_config.effective_proxy_password();
    let ProxyPasswordResolution {
        fields: proxy_fields,
        preserve_password,
    } = resolve_proxy_password(
        &stored_config,
        &stored_password,
        proxy_url,
        proxy_port,
        proxy_username,
        proxy_password,
        clear_proxy_password,
    );

    // Use a raw client (no system-proxy fallback) purely for connectivity tests.
    let configured_proxy = build_single_url_proxy_settings(
        ProxySource::AppConfig,
        &proxy_fields,
        Some(DEFAULT_NO_PROXY_VALUE.to_string()),
    )?;
    let test_proxy = configured_proxy.clone();
    let test_client = build_http_client_with_proxy(test_proxy)?;

    if !proxy_fields.url.is_empty()
        && check_url(&test_client, "https://cloudflare.com/cdn-cgi/trace")
            .await
            .is_err()
        && check_url(&test_client, "https://baidu.com").await.is_err()
    {
        return Err(AppError::network(current_locale().proxy_test_failed()));
    }

    let ProxyFields {
        url,
        port,
        username,
        password,
    } = proxy_fields;

    let next_client = with_config_mut(move |config| {
        config.proxy_url = url;
        config.proxy_port = port;
        config.proxy_username = username;
        // A blank write-only field keeps the existing password state only for
        // the same proxy endpoint and unless the user explicitly clears it.
        if !preserve_password {
            config.set_proxy_password(password);
        }
        network_config::build_http_client_from_config(config)
    })?;

    state.replace_client(next_client);

    Ok(())
}

#[tauri::command]
pub async fn save_pypi_mirror(pypi_mirror: String, state: State<'_, AppState>) -> Result<()> {
    let trimmed = pypi_mirror.trim();

    // An empty value means "use pypi.org directly" (see
    // `normalize_default_index`); testing the default source would block users
    // from removing a mirror they can no longer reach.
    let normalized_for_save = if trimmed.is_empty() {
        String::new()
    } else {
        let normalized_default_index = normalize_default_index(trimmed);
        let check_url_value = format!("{}/", normalized_default_index);
        let client = state.client();
        check_url(&client, &check_url_value).await?;
        normalized_default_index
    };

    with_config_mut(move |config| {
        config.pypi_mirror = normalized_for_save;
        Ok(())
    })
}

define_save_config_command!(save_close_to_tray, close_to_tray: bool, close_to_tray);
define_save_config_command!(
    save_autostart_minimize_to_tray,
    autostart_minimize_to_tray: bool,
    autostart_minimize_to_tray
);
define_save_config_command!(save_nodejs_mirror, nodejs_mirror: String, nodejs_mirror);
define_save_config_command!(save_npm_registry, npm_registry: String, npm_registry);

#[tauri::command]
pub async fn save_python_mirror(python_mirror: String) -> Result<()> {
    let python_mirror = python_mirror.trim().to_string();
    with_config_mut(move |config| {
        config.python_mirror = python_mirror;
        Ok(())
    })
}

#[tauri::command]
pub async fn save_uv_mirror(uv_mirror: String) -> Result<()> {
    let uv_mirror = uv_mirror.trim().to_string();
    with_config_mut(move |config| {
        config.uv_mirror = uv_mirror;
        Ok(())
    })
}

#[tauri::command]
pub async fn save_allow_local_dns_probe(allow_local_dns_probe: bool) -> Result<()> {
    with_config_mut(move |config| {
        config.allow_local_dns_probe = allow_local_dns_probe;
        Ok(())
    })
}

#[tauri::command]
pub async fn test_network_source(
    kind: NetworkSourceKind,
    value: String,
    stage: ProbeStage,
    state: State<'_, AppState>,
) -> Result<ProbeResult> {
    let config = load_config()?;
    let allow_local_dns = config.allow_local_dns_probe;
    let client = state.client();
    let url =
        network_config::source_probe_url(kind, &value, config.as_ref(), &client, allow_local_dns)
            .await?;

    if kind == NetworkSourceKind::Pypi {
        probe_pypi(&client, &url, stage, allow_local_dns).await
    } else {
        probe_endpoint(&client, &url, stage, allow_local_dns).await
    }
}

#[tauri::command]
pub async fn test_http_proxy(
    proxy_url: String,
    proxy_port: String,
    proxy_username: String,
    proxy_password: String,
) -> Result<ProbeResult> {
    let stored_config = load_config()?;
    let stored_password = stored_config.effective_proxy_password();
    let proxy_fields = resolve_proxy_password(
        &stored_config,
        &stored_password,
        proxy_url,
        proxy_port,
        proxy_username,
        proxy_password,
        false,
    )
    .fields;
    let proxy = build_single_url_proxy_settings(
        ProxySource::AppConfig,
        &proxy_fields,
        Some(DEFAULT_NO_PROXY_VALUE.to_string()),
    )?;
    let client = build_http_client_with_proxy(proxy)?;
    const SPEED_URL: &str = "https://speed.cloudflare.com/__down?bytes=1048576";

    match probe_endpoint(&client, SPEED_URL, ProbeStage::Both, false).await {
        Ok(result) => Ok(result),
        Err(_) => {
            let mut latency =
                probe_endpoint(&client, "https://www.baidu.com", ProbeStage::Latency, false)
                    .await?;
            latency.speed_bps = None;
            Ok(latency)
        }
    }
}

#[tauri::command]
pub async fn save_use_uv_for_deps(use_uv_for_deps: bool) -> Result<()> {
    if use_uv_for_deps && !component::is_uv_installed() {
        return Err(AppError::other(current_locale().uv_required_for_deps()));
    }

    with_config_mut(move |config| {
        config.use_uv_for_deps = use_uv_for_deps;
        Ok(())
    })
}

define_save_config_command!(
    save_check_instance_update,
    check_instance_update: bool,
    check_instance_update
);
define_save_config_command!(
    save_check_component_update,
    check_component_update: bool,
    check_component_update
);
define_save_config_command!(
    save_auto_check_launcher_update,
    auto_check_launcher_update: bool,
    auto_check_launcher_update
);
define_save_config_command!(
    save_auto_update_launcher,
    auto_update_launcher: bool,
    auto_update_launcher
);
define_save_config_command!(
    save_persist_instance_state,
    persist_instance_state: bool,
    persist_instance_state
);
define_save_config_command!(
    save_notifications_enabled,
    notifications_enabled: bool,
    notifications_enabled
);
define_save_config_command!(
    save_notification_alerts_enabled,
    notification_alerts_enabled: bool,
    notification_alerts_enabled
);
define_save_config_command!(
    save_notification_completions_enabled,
    notification_completions_enabled: bool,
    notification_completions_enabled
);
define_save_config_command!(
    save_use_short_instance_id,
    use_short_instance_id: bool,
    use_short_instance_id
);
define_save_config_command!(
    save_ignore_external_path,
    ignore_external_path: bool,
    ignore_external_path
);
define_save_config_command!(
    save_lock_check_extension_whitelist,
    lock_check_extension_whitelist: bool,
    lock_check_extension_whitelist
);
define_save_config_command!(
    save_command_palette_enabled,
    command_palette_enabled: bool,
    command_palette_enabled
);
define_save_config_command!(
    save_ignored_launcher_version,
    ignored_launcher_version: String,
    ignored_launcher_version
);

/// Appearance preferences are shared by every window (launcher and chat), so a
/// save must notify the other windows instead of only updating the caller.
#[derive(Clone, serde::Serialize)]
struct PreferencesChangedEvent {
    theme_preference: ThemePreference,
    language_preference: LanguagePreference,
    reduce_motion_preference: ReduceMotionPreference,
}

fn emit_preferences_changed(app_handle: &AppHandle) {
    let config = match load_config() {
        Ok(config) => config,
        Err(error) => {
            log::warn!(
                "Failed to load config for preferences-changed event: {}",
                error
            );
            return;
        }
    };
    let payload = PreferencesChangedEvent {
        theme_preference: config.theme_preference,
        language_preference: config.language_preference,
        reduce_motion_preference: config.reduce_motion_preference,
    };
    if let Err(error) = app_handle.emit("preferences-changed", payload) {
        log::warn!("Failed to emit preferences-changed: {}", error);
    }
}

#[tauri::command]
pub fn save_theme_preference(
    theme_preference: ThemePreference,
    app_handle: AppHandle,
) -> Result<()> {
    with_config_mut(move |config| {
        config.theme_preference = theme_preference;
        Ok(())
    })?;
    emit_preferences_changed(&app_handle);
    Ok(())
}

#[tauri::command]
pub fn save_reduce_motion_preference(
    reduce_motion_preference: ReduceMotionPreference,
    app_handle: AppHandle,
) -> Result<()> {
    with_config_mut(move |config| {
        config.reduce_motion_preference = reduce_motion_preference;
        Ok(())
    })?;
    emit_preferences_changed(&app_handle);
    Ok(())
}

#[tauri::command]
pub fn save_language_preference(
    language_preference: LanguagePreference,
    app_handle: AppHandle,
) -> Result<()> {
    with_config_mut(move |config| {
        config.language_preference = language_preference;
        Ok(())
    })?;

    crate::tray::refresh_tray_menu(&app_handle);
    emit_preferences_changed(&app_handle);
    Ok(())
}

#[tauri::command]
pub fn save_tray_style(tray_style: TrayStyle, app_handle: AppHandle) -> Result<()> {
    let previous = load_config()?.tray_style;

    with_config_mut(move |config| {
        config.tray_style = tray_style;
        Ok(())
    })?;

    let Err(error) = crate::tray::apply_tray_style(&app_handle, tray_style) else {
        return Ok(());
    };

    // The style is already stored, and applying it removes the old tray icon
    // before building the new one, so a failure here would leave the session
    // without a tray icon while the frontend rolls its optimistic update back.
    // Restore both the stored value and the previous icon.
    if let Err(rollback_error) = with_config_mut(move |config| {
        config.tray_style = previous;
        Ok(())
    }) {
        log::error!(
            "Failed to roll back the tray style after a failed switch: {}",
            rollback_error
        );
    }
    if let Err(restore_error) = crate::tray::apply_tray_style(&app_handle, previous) {
        log::error!(
            "Failed to restore the previous tray icon after a failed switch: {}",
            restore_error
        );
    }

    Err(error)
}

#[tauri::command]
pub async fn save_instance_source_enabled(source: String, enabled: bool) -> Result<()> {
    let source = source.trim().to_string();
    // Only accept ids of registered sources so the config cannot accumulate
    // entries for unknown or retired integrations.
    let registered = crate::instance::discovery::global_registry()
        .source_infos()
        .iter()
        .any(|info| info.id == source);
    if !registered {
        return Err(AppError::other(format!(
            "Unknown instance source: {}",
            source
        )));
    }
    with_config_mut(move |config| {
        if enabled {
            config.instance_source_enabled.remove(&source);
        } else {
            config.instance_source_enabled.insert(source, false);
        }
        Ok(())
    })
}

#[tauri::command]
pub async fn save_instance_scan_paths(paths: Vec<String>) -> Result<Vec<String>> {
    let paths = crate::instance::validate_scan_paths(&paths)?;
    let stored = paths.clone();
    with_config_mut(move |config| {
        config.instance_scan_paths = stored;
        Ok(())
    })?;
    Ok(paths)
}

#[cfg(test)]
mod tests {
    use super::*;

    fn stored_proxy_config() -> AppConfig {
        AppConfig {
            proxy_url: "http://old-proxy.example".into(),
            proxy_port: "8080".into(),
            proxy_username: "alice".into(),
            ..AppConfig::default()
        }
    }

    #[test]
    fn blank_password_reuses_stored_password_only_for_same_endpoint() {
        let config = stored_proxy_config();
        let same = resolve_proxy_password(
            &config,
            "stored-secret",
            " http://old-proxy.example ".into(),
            " 8080 ".into(),
            " alice ".into(),
            String::new(),
            false,
        );
        assert_eq!(same.fields.password, "stored-secret");
        assert!(same.preserve_password);

        for (url, port, username) in [
            ("http://new-proxy.example", "8080", "alice"),
            ("http://old-proxy.example", "9090", "alice"),
            ("http://old-proxy.example", "8080", "bob"),
            ("", "", ""),
        ] {
            let changed = resolve_proxy_password(
                &config,
                "stored-secret",
                url.into(),
                port.into(),
                username.into(),
                String::new(),
                false,
            );
            assert_eq!(changed.fields.password, "");
            assert!(!changed.preserve_password, "reused password for {url}");
        }
    }

    #[test]
    fn submitted_password_wins_unless_clear_flag_is_set() {
        let config = stored_proxy_config();
        for (url, port, username) in [
            ("http://old-proxy.example", "8080", "alice"),
            ("http://new-proxy.example", "9090", "bob"),
        ] {
            let given = resolve_proxy_password(
                &config,
                "stored-secret",
                url.into(),
                port.into(),
                username.into(),
                "new-secret".into(),
                false,
            );
            assert_eq!(given.fields.password, "new-secret");
            assert!(!given.preserve_password);
        }

        for submitted in [String::new(), "new-secret".into()] {
            let cleared = resolve_proxy_password(
                &config,
                "stored-secret",
                "http://old-proxy.example".into(),
                "8080".into(),
                "alice".into(),
                submitted,
                true,
            );
            assert_eq!(cleared.fields.password, "");
            assert!(!cleared.preserve_password);
        }
    }
}
