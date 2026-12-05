mod archive;
mod backup;
mod chat_window;
mod commands;
mod component;
mod config;
mod diagnostics;
mod download;
mod download_control;
mod error;
mod i18n;
mod instance;
mod network;
mod notify;
mod platform;
mod process;
mod scheduler;
mod setup;
mod tasks;
mod tray;
mod utils;
mod validation;
mod webview_shortcuts;

pub(crate) use network::{
    dashboard_chat, desktop_session, github, network_config, update_check, updater,
};
pub(crate) use tray::tray_panel;

use std::sync::RwLock;
use std::time::Duration;

use reqwest::Client;
use tauri::Manager as _;
#[cfg(not(target_os = "macos"))]
use tauri_plugin_decorum::WebviewWindowExt as _;
use tauri_plugin_log::{fern, Target, TargetKind};
use tauri_plugin_window_state::StateFlags;

use commands::AppState;
use config::{load_config, with_manifest_mut};
pub use error::{AppError, ErrorKind, Result};
use process::ProcessManager;
use utils::log_bus::LogEntry;
use utils::log_redact;

pub(crate) const MIN_WINDOW_WIDTH: u32 = 640;
pub(crate) const MIN_WINDOW_HEIGHT: u32 = 480;

fn validate_window_state() {
    let state_path = match utils::paths::launcher_config_dir() {
        Some(d) => d.join(".window-state.json"),
        None => return,
    };

    let content = match std::fs::read_to_string(&state_path) {
        Ok(c) => c,
        Err(_) => return,
    };

    let mut value: serde_json::Value = match serde_json::from_str(&content) {
        Ok(v) => v,
        Err(_) => return,
    };

    let mut modified = false;

    if let Some(main) = value.get_mut("main") {
        if let Some(width) = main.get("width").and_then(|v| v.as_u64()) {
            if width < MIN_WINDOW_WIDTH as u64 {
                main["width"] = serde_json::json!(MIN_WINDOW_WIDTH);
                modified = true;
            }
        }
        if let Some(height) = main.get("height").and_then(|v| v.as_u64()) {
            if height < MIN_WINDOW_HEIGHT as u64 {
                main["height"] = serde_json::json!(MIN_WINDOW_HEIGHT);
                modified = true;
            }
        }
    }

    if modified {
        if let Ok(json) = serde_json::to_string_pretty(&value) {
            let _ = std::fs::write(&state_path, json);
        }
    }
}

/// Shows and focuses the main window, recreating it if it was destroyed.
///
/// On macOS the process keeps running after the main window is closed
/// (when `close_to_tray` is disabled), so the window may no longer exist
/// when the app is re-activated.
fn show_or_recreate_main_window(app_handle: &tauri::AppHandle) {
    if app_handle.get_webview_window("main").is_some() {
        setup::request_show_main_window(app_handle);
        return;
    }

    if let Err(e) = recreate_main_window(app_handle) {
        log::error!("Failed to recreate main window: {}", e);
    }
}

fn recreate_main_window(app_handle: &tauri::AppHandle) -> tauri::Result<()> {
    setup::prepare_recreated_window(app_handle);
    setup::create_main_window(app_handle)?;
    setup::spawn_window_show_fallback(app_handle.clone());
    Ok(())
}

/// Exits the app, destroying every webview window first.
///
/// `AppHandle::exit` stops the event loop without destroying windows, so
/// WebView2 would still hold live `Chrome_WidgetWin_0` windows when the
/// process terminates and Chromium fails to unregister that class
/// (Error 1412). Destroying the windows first runs that teardown while
/// the event loop still pumps messages.
pub(crate) fn exit_app(app_handle: &tauri::AppHandle) {
    for window in app_handle.webview_windows().values() {
        let _ = window.destroy();
    }
    app_handle.exit(0);
}

#[cfg(not(target_os = "macos"))]
fn overlay_titlebar_plugin() -> tauri::plugin::TauriPlugin<tauri::Wry> {
    tauri_plugin_decorum::init()
}

/// macOS gets its overlay titlebar from `titleBarStyle`, and decorum's
/// traffic-light positioning panics when the window has no superview yet.
#[cfg(target_os = "macos")]
fn overlay_titlebar_plugin() -> tauri::plugin::TauriPlugin<tauri::Wry> {
    tauri::plugin::Builder::new("decorum-disabled").build()
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
#[allow(clippy::expect_used)]
pub fn run() {
    #[cfg(target_os = "linux")]
    {
        std::env::set_var("WEBKIT_DISABLE_DMABUF_RENDERER", "1");
        std::env::set_var("GDK_BACKEND", "x11");
    }

    utils::paths::ensure_data_dirs().expect("Failed to create data directories");
    // Earlier builds stored OpenAPI keys in the manifest; drop them before any
    // instance record is rewritten with the dashboard login fields.
    if let Err(error) = config::scrub_openapi_keys() {
        log::warn!(
            "Failed to remove stored OpenAPI keys: {}",
            log_redact::redact_text(&error.to_string())
        );
    }
    tasks::initialize();
    scheduler::initialize();
    github::init_releases_cache();
    component::init_component_updates_cache();
    validate_window_state();

    utils::log_bus::init_log_channel();
    let dispatch = tauri_plugin_log::fern::Dispatch::new().chain(
        tauri_plugin_log::fern::Output::call(move |record| {
            // Persisted lines only accept the four UI levels; fold trace down.
            let level = if record.level() == log::Level::Trace {
                "debug".to_string()
            } else {
                record.level().to_string().to_lowercase()
            };
            utils::log_bus::dispatch_entry(LogEntry {
                source: "system".to_string(),
                level,
                message: record.args().to_string(),
                timestamp: chrono::Local::now().to_rfc3339(),
            });
        }),
    );

    tauri::Builder::default()
        .plugin(tauri_plugin_updater::Builder::new().build())
        .plugin(tauri_plugin_single_instance::init(|app, _args, _cwd| {
            show_or_recreate_main_window(app);
        }))
        .plugin(
            tauri_plugin_autostart::Builder::new()
                .arg("--autostart")
                .build(),
        )
        .plugin(
            tauri_plugin_window_state::Builder::new()
                .with_state_flags(
                    StateFlags::SIZE
                        | StateFlags::POSITION
                        | StateFlags::MAXIMIZED
                        | StateFlags::DECORATIONS
                        | StateFlags::FULLSCREEN,
                )
                // The chat window is tracked: the plugin restores its geometry
                // on creation and only applies a saved position that still
                // intersects a monitor. The tray panel positions itself from
                // the tray icon rect, so it stays denylisted.
                .with_denylist(&[tray_panel::PANEL_LABEL])
                .build(),
        )
        .plugin(
            tauri_plugin_log::Builder::new()
                .targets([
                    Target::new(TargetKind::Stdout),
                    Target::new(TargetKind::Dispatch(dispatch)),
                ])
                .level(if cfg!(debug_assertions) {
                    log::LevelFilter::Debug
                } else {
                    log::LevelFilter::Info
                })
                .with_colors(fern::colors::ColoredLevelConfig::default())
                .build(),
        )
        .plugin(tauri_plugin_opener::init())
        .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_notification::init())
        .plugin(overlay_titlebar_plugin())
        .plugin(webview_shortcuts::plugin())
        .manage(setup::StartupWindowState::new())
        .manage(tray_panel::TrayPanelState::default())
        .manage(chat_window::ChatWindowState::default())
        .manage(dashboard_chat::DashboardAuthState::default())
        .manage(desktop_session::DesktopSessionState::default())
        .manage(updater::LauncherUpdateState::default())
        .manage({
            let startup_client = (|| {
                let config = load_config()?;
                network_config::build_http_client_from_config(config.as_ref())
            })()
            .unwrap_or_else(|e| {
                log::warn!(
                    "Failed to initialize HTTP client with proxy settings, falling back to default client: {}",
                    log_redact::redact_text(&e.to_string())
                );
                Client::builder()
                    .timeout(Duration::from_secs(30))
                    .build()
                    .expect("Failed to create fallback HTTP client")
            });
            AppState {
                client: RwLock::new(startup_client),
                process_manager: ProcessManager::new(),
            }
        })
        .setup(|app| {
            let main_window = setup::create_main_window(app.handle())?;
            #[cfg(not(target_os = "macos"))]
            main_window.create_overlay_titlebar()?;
            setup::on_setup(app)
        })
        .on_window_event(move |window, event| {
            if window.label() == tray_panel::PANEL_LABEL {
                match event {
                    tauri::WindowEvent::Focused(false) => tray_panel::handle_blur(window),
                    tauri::WindowEvent::CloseRequested { api, .. } => {
                        api.prevent_close();
                        tray_panel::hide_panel(window.app_handle());
                    }
                    _ => {}
                }
                return;
            }

            if window.label() == chat_window::CHAT_LABEL {
                // A secondary window: closing it just destroys it, without
                // the main window's hide-to-tray or exit-on-close handling.
                return;
            }

            if let tauri::WindowEvent::CloseRequested { api, .. } = event {
                if load_config().map(|c| c.close_to_tray).unwrap_or(true) {
                    api.prevent_close();
                    let _ = window.hide();
                } else {
                    // The prewarmed `tray-panel` window is never destroyed, so
                    // the window list stays non-empty after the main window is
                    // closed and the process would linger without any UI.
                    // Exit explicitly instead. macOS keeps the process alive so
                    // the dock icon can reopen the window.
                    #[cfg(not(target_os = "macos"))]
                    {
                        api.prevent_close();
                        exit_app(window.app_handle());
                    }
                }
            }
        })
        .invoke_handler(tauri::generate_handler![
            commands::get_app_snapshot,
            // Window
            chat_window::open_chat_window,
            chat_window::chat_window_target,
            commands::show_main_window,
            commands::set_window_theme,
            commands::set_tray_panel_height,
            commands::hide_tray_panel,
            commands::notify_tray_panel_ready,
            commands::quit_app,
            // Config
            commands::save_github_proxy,
            commands::save_proxy,
            commands::save_pypi_mirror,
            commands::save_nodejs_mirror,
            commands::save_npm_registry,
            commands::save_python_mirror,
            commands::save_uv_mirror,
            commands::save_allow_local_dns_probe,
            commands::save_use_uv_for_deps,
            commands::save_close_to_tray,
            commands::save_autostart_minimize_to_tray,
            commands::save_check_instance_update,
            commands::save_check_component_update,
            commands::save_auto_check_launcher_update,
            commands::save_auto_update_launcher,
            commands::save_persist_instance_state,
            commands::save_notifications_enabled,
            commands::save_notification_alerts_enabled,
            commands::save_notification_completions_enabled,
            commands::save_ignore_external_path,
            commands::save_use_short_instance_id,
            commands::save_lock_check_extension_whitelist,
            commands::save_command_palette_enabled,
            commands::save_ignored_launcher_version,
            commands::save_instance_source_enabled,
            commands::save_instance_scan_paths,
            commands::save_theme_preference,
            commands::save_reduce_motion_preference,
            commands::save_language_preference,
            commands::save_tray_style,
            commands::test_network_source,
            commands::test_http_proxy,
            commands::is_linux,
            // Data Directory
            commands::set_data_dir,
            commands::open_folder,
            // Components
            commands::install_component,
            commands::reinstall_component,
            commands::uninstall_component,
            commands::check_component_updates,
            // GitHub
            commands::fetch_releases,
            commands::check_instance_updates,
            // AstrBot dashboard chat
            dashboard_chat::chat_send_message,
            dashboard_chat::chat_resume_run,
            dashboard_chat::chat_upload_file,
            dashboard_chat::chat_fetch_media,
            dashboard_chat::dashboard_api_request,
            dashboard_chat::get_webui_session,
            // Launcher updater
            updater::check_launcher_update,
            updater::download_launcher_update,
            updater::install_launcher_update,
            // Version Management
            commands::install_version,
            commands::pause_download,
            commands::resume_download,
            commands::cancel_download,
            commands::list_tasks,
            commands::cancel_task,
            commands::pause_task,
            commands::resume_task,
            commands::remove_task,
            commands::clear_finished_tasks,
            // Scheduled tasks
            commands::list_scheduled_jobs,
            commands::save_scheduled_job,
            commands::delete_scheduled_job,
            commands::set_scheduled_job_enabled,
            commands::run_scheduled_job_now,
            commands::uninstall_version,
            // Troubleshooting
            commands::check_lock,
            commands::clear_instance_data,
            commands::clear_instance_venv,
            commands::clear_pycache,
            commands::clear_uv_cache,
            commands::repair_instance,
            commands::rebuild_instance_manifest,
            // Logs and diagnostics
            commands::get_instance_logs,
            commands::export_diagnostics_bundle,
            // Instance Management
            commands::open_instance_core_folder,
            commands::create_instance,
            commands::delete_instance,
            commands::update_instance,
            commands::start_instance,
            commands::stop_instance,
            commands::restart_instance,
            commands::check_instance_health,
            commands::list_discovered_instances,
            // Instance Data
            commands::list_instance_personas,
            commands::save_instance_personas,
            commands::list_instance_persona_folders,
            commands::list_instance_cron_jobs,
            commands::save_instance_cron_jobs,
            commands::list_instance_config_files,
            commands::read_instance_config_file,
            commands::write_instance_config_file,
            commands::list_instance_knowledge_bases,
            commands::delete_instance_knowledge_base,
            commands::copy_instance_data,
            // Instance plugins
            commands::fetch_plugin_market,
            commands::list_instance_plugins,
            commands::install_instance_plugin,
            commands::set_instance_plugin_enabled,
            commands::uninstall_instance_plugin,
            // Instance skills
            commands::list_instance_skills,
            commands::list_instance_plugin_skills,
            commands::list_instance_skill_files,
            commands::read_instance_skill_file,
            commands::write_instance_skill_file,
            commands::set_instance_skill_enabled,
            commands::delete_instance_skill,
            commands::install_instance_skill_zip,
            // Resource Monitoring
            commands::get_instance_resource_history,
            commands::set_resource_alert_threshold,
            commands::get_resource_alert_threshold,
            // Backup
            commands::create_backup,
            commands::create_hot_backup,
            commands::restore_backup,
            commands::delete_backup,
        ])
        .build(tauri::generate_context!())
        .expect("error while building tauri application")
        .run(move |app_handle, event| {
            #[cfg(target_os = "macos")]
            if let tauri::RunEvent::Reopen { .. } = &event {
                show_or_recreate_main_window(app_handle);
            }

            if matches!(event, tauri::RunEvent::Exit) {
                let state: tauri::State<'_, AppState> = app_handle.state();
                // Persist tracked instance IDs if enabled
                if let Ok(cfg) = load_config() {
                    if cfg.persist_instance_state {
                        let tracked_ids = state.process_manager.get_active_ids();
                        let _ = with_manifest_mut(|manifest| {
                            manifest.tracked_instances_snapshot = tracked_ids;
                            Ok(())
                        });
                    }
                }
                log::info!("Application exiting, stopping all instances...");
                state.process_manager.stop_all_blocking();
            }
        });
}
