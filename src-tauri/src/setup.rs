use std::sync::atomic::{AtomicBool, Ordering};
use std::time::Duration;

use tauri::Emitter as _;
use tauri::Manager as _;
#[cfg(target_os = "linux")]
use webkit2gtk::{HardwareAccelerationPolicy, SettingsExt as _, WebViewExt as _};

use crate::commands::{self, AppState};
use crate::config::{load_config, load_manifest, with_manifest_mut, ThemePreference};
use crate::tray;
use crate::utils::log_bus as log_channel;

const WINDOW_SHOW_FALLBACK_DELAY: Duration = Duration::from_secs(5);
const WINDOW_SHOW_RETRY_DELAY: Duration = Duration::from_secs(1);
const WINDOW_SHOW_MAX_ATTEMPTS: usize = 3;

const LIGHT_WINDOW_BACKGROUND: tauri::window::Color = tauri::window::Color(255, 255, 255, 255);
const DARK_WINDOW_BACKGROUND: tauri::window::Color = tauri::window::Color(36, 36, 36, 255);
const TRANSPARENT_WINDOW_BACKGROUND: tauri::window::Color = tauri::window::Color(0, 0, 0, 0);

/// Windows 11 RTM build, the minimum for Mica system backdrops.
#[cfg(target_os = "windows")]
const WINDOWS_11_FIRST_BUILD: u32 = 22000;
/// Windows 11 22H2 build, the minimum for Mica Alt (`DWMSBT_TABBEDWINDOW`).
#[cfg(target_os = "windows")]
const WINDOWS_11_22H2_BUILD: u32 = 22621;

/// Origins the launcher window itself is served from across platforms and
/// build modes. Single source of truth for sub-frame bridge scripts: a
/// cross-origin frame cannot read its parent's origin, so it addresses the
/// launcher by trying each origin here and letting the browser deliver only
/// to the one that matches.
pub(crate) const LAUNCHER_ORIGINS: &[&str] = &[
    "http://tauri.localhost",
    "https://tauri.localhost",
    "tauri://localhost",
    "http://localhost:1420",
];

/// Render `origins` as a JavaScript array literal for injection into bridge
/// scripts.
fn origins_js_array(origins: &[&str]) -> String {
    let literals: Vec<String> = origins.iter().map(|origin| format!("{origin:?}")).collect();
    format!("[{}]", literals.join(", "))
}

/// Renders [`LAUNCHER_ORIGINS`] as a JavaScript array literal for injection
/// into bridge scripts.
pub(crate) fn launcher_origins_js_array() -> String {
    origins_js_array(LAUNCHER_ORIGINS)
}

/// Initialization script applied to every document the main window loads,
/// including cross-origin frames: the hosted AstrBot WebUI runs in an
/// iframe the launcher page cannot touch, so the Vue side `postMessage`s
/// the Rust-issued session after the frame loads and this listener applies
/// it inside the frame. Only loopback dashboard origins participate, only
/// known launcher origins may send, and the listener removes itself after
/// one applied session so SPA navigation does not re-consume it. Mirrors
/// the bootstrap strategy of AstrBot-Desktop's `bridge_bootstrap.js`.
///
/// `__LAUNCHER_ORIGINS__` is replaced by [`webui_session_bridge_script`].
const WEBUI_SESSION_BRIDGE: &str = r#"
(function () {
  if (window.parent === window) return;
  var origin = window.location.origin;
  if (!/^https?:\/\/(127\.0\.0\.1|localhost)(:\d+)?$/i.test(origin)) return;
  var ALLOWED_ORIGINS = __LAUNCHER_ORIGINS__;
  var apply = function (event) {
    if (ALLOWED_ORIGINS.indexOf(event.origin) === -1) return;
    var data = event.data;
    if (!data || data.type !== "astrbot-go-webui-session") return;
    if (typeof data.token !== "string" || !data.token) return;
    if (typeof data.username !== "string" || !data.username) return;
    window.removeEventListener("message", apply);
    ["change_pwd_hint", "md5_pwd_hint", "password_upgrade_required"].forEach(function (key) {
      try { localStorage.removeItem(key); } catch (e) {}
    });
    try { localStorage.setItem("user", data.username); } catch (e) {}
    try { localStorage.setItem("token", data.token); } catch (e) {}
    var hash = window.location.hash || "";
    if (/^#\/auth\/(login|setup)([/?]|$)/.test(hash)) window.location.hash = "/welcome";
  };
  window.addEventListener("message", apply);
})();
"#;

/// Builds the bridge script with the launcher origins that may send it a
/// session. The Vite dev server origin is trusted in debug builds only: a
/// packaged release must not accept a local process that squats the dev port
/// as a session sender. [`LAUNCHER_ORIGINS`] is the full list shared with the
/// tab-shortcut bridge; the session bridge drops the dev origin in release
/// builds.
fn webui_session_bridge_script() -> String {
    let mut allowed_origins = LAUNCHER_ORIGINS.to_vec();
    if !cfg!(debug_assertions) {
        allowed_origins.retain(|origin| *origin != "http://localhost:1420");
    }
    WEBUI_SESSION_BRIDGE.replace("__LAUNCHER_ORIGINS__", &origins_js_array(&allowed_origins))
}

#[derive(Clone, Copy, PartialEq, Eq)]
pub(crate) enum RevealOutcome {
    Shown,
    HiddenByAutostart,
}

pub(crate) struct StartupWindowState {
    frontend_ready: AtomicBool,
    startup_handled: AtomicBool,
    show_pending: AtomicBool,
}

impl StartupWindowState {
    pub(crate) fn new() -> Self {
        Self {
            frontend_ready: AtomicBool::new(false),
            startup_handled: AtomicBool::new(false),
            show_pending: AtomicBool::new(false),
        }
    }

    fn mark_frontend_ready(&self) {
        self.frontend_ready.store(true, Ordering::Release);
        self.startup_handled.store(true, Ordering::Release);
    }

    fn mark_startup_hidden(&self) {
        self.startup_handled.store(true, Ordering::Release);
    }

    fn is_startup_handled(&self) -> bool {
        self.startup_handled.load(Ordering::Acquire)
    }

    fn can_reveal_now(&self) -> bool {
        self.frontend_ready.load(Ordering::Acquire) || self.startup_handled.load(Ordering::Acquire)
    }

    fn request_show(&self) {
        self.show_pending.store(true, Ordering::Release);
    }

    fn is_show_pending(&self) -> bool {
        self.show_pending.load(Ordering::Acquire)
    }

    fn clear_show_pending(&self) {
        self.show_pending.store(false, Ordering::Release);
    }

    fn prepare_recreated_window(&self) {
        self.frontend_ready.store(false, Ordering::Release);
        self.startup_handled.store(false, Ordering::Release);
        self.request_show();
    }
}

pub fn create_main_window(app: &tauri::AppHandle) -> tauri::Result<tauri::WebviewWindow> {
    let window_config = app
        .config()
        .app
        .windows
        .iter()
        .find(|window| window.label == "main")
        .cloned()
        .unwrap_or_default();
    let preference = load_config()
        .map(|config| config.theme_preference)
        .unwrap_or_default();
    let initialization_script = format!(
        "window.__ASTRBOT_THEME_PREFERENCE__ = \"{}\";",
        theme_preference_value(preference)
    );

    // The config disables decorations for the custom title bar on every
    // platform. macOS still needs the native title bar so its traffic lights
    // stay reachable, and `titleBarStyle: Overlay` keeps the content below it.
    #[cfg(target_os = "macos")]
    let builder = tauri::WebviewWindowBuilder::from_config(app, &window_config)?.decorations(true);
    #[cfg(not(target_os = "macos"))]
    let builder = tauri::WebviewWindowBuilder::from_config(app, &window_config)?;

    let window = builder
        .initialization_script(initialization_script)
        // Second script: applies to iframes too (WebView2 injects
        // document-created scripts into every frame), so the hosted WebUI
        // can receive the passwordless session. See `WEBUI_SESSION_BRIDGE`.
        .initialization_script(webui_session_bridge_script())
        .build()?;
    configure_main_window(&window);
    Ok(window)
}

fn theme_preference_value(preference: ThemePreference) -> &'static str {
    match preference {
        ThemePreference::System => "system",
        ThemePreference::Light => "light",
        ThemePreference::Dark => "dark",
    }
}

pub fn on_setup(app: &tauri::App) -> std::result::Result<(), Box<dyn std::error::Error>> {
    // The data directory is resolved before the log plugin is installed, so
    // the mode chosen at boot is logged here where it is actually recorded.
    log::info!(
        "Data directory mode: {}",
        crate::utils::paths::data_dir_mode().as_str()
    );

    hide_window_for_autostart(app);
    spawn_window_show_fallback(app.handle().clone());

    let state: tauri::State<'_, AppState> = app.state();
    state.process_manager.start_monitor(app.handle().clone());

    // Register before any forwarder can show a notification: toasts shown
    // before a click handler exists never report their activation.
    crate::notify::register_click_handler(app.handle());
    spawn_event_forwarder(app);
    spawn_log_forwarder(app);
    spawn_log_persister();
    spawn_resource_alert_forwarder(app);
    crate::scheduler::start(app.handle().clone());
    tray::build_tray(app)?;
    crate::tray_panel::prewarm(app.handle());
    restore_instances(app);

    Ok(())
}

pub fn configure_main_window(window: &tauri::WebviewWindow) {
    apply_initial_background(window);
    #[cfg(target_os = "windows")]
    {
        // The backdrop must be applied first: setting a system backdrop can
        // reset the corner preference, so rounding has to come after it.
        apply_windows_backdrop(window);
        apply_windows_corner_preference(window);
        apply_crisp_window_icon(window);
    }

    #[cfg(target_os = "linux")]
    let _ = window.with_webview(|webview| {
        if let Some(settings) = webview.inner().settings() {
            settings.set_hardware_acceleration_policy(HardwareAccelerationPolicy::Never);
        }
    });

    #[cfg(not(target_os = "macos"))]
    let _ = window.set_decorations(false);

    let _ = window.set_min_size(Some(tauri::LogicalSize::new(
        crate::MIN_WINDOW_WIDTH as f64,
        crate::MIN_WINDOW_HEIGHT as f64,
    )));
}

/// `generate_context!` loads the default window icon before the process becomes
/// DPI aware, so it is always a 32px image. Windows scales that small window icon
/// up for the taskbar, which blurs it on high-DPI displays. Set the largest
/// embedded entry instead so the shell always downscales.
#[cfg(target_os = "windows")]
pub(crate) fn apply_crisp_window_icon(window: &tauri::WebviewWindow) {
    match tauri::image::Image::from_app_icon_resource(256) {
        Ok(icon) => {
            if let Err(error) = window.set_icon(icon) {
                log::warn!("Failed to apply the window icon: {error}");
            }
        }
        Err(error) => log::warn!("Failed to load the window icon resource: {error}"),
    }
}

fn apply_initial_background(window: &tauri::WebviewWindow) {
    apply_window_background(window, window_backdrop_is_transparent());
}

/// Applies the initial window background: fully transparent where a native
/// material must show through the webview, otherwise the theme's colour so
/// the window never flashes a wrong tint while the page loads.
pub(crate) fn apply_window_background(window: &tauri::WebviewWindow, transparent: bool) {
    let preference = load_config()
        .map(|config| config.theme_preference)
        .unwrap_or_default();
    let dark = match preference {
        ThemePreference::Dark => true,
        ThemePreference::Light => false,
        ThemePreference::System => window
            .theme()
            .map(|theme| theme == tauri::Theme::Dark)
            .unwrap_or(false),
    };
    let color = if transparent {
        TRANSPARENT_WINDOW_BACKGROUND
    } else if dark {
        DARK_WINDOW_BACKGROUND
    } else {
        LIGHT_WINDOW_BACKGROUND
    };

    if let Err(error) = window.set_background_color(Some(color)) {
        log::warn!(
            "Failed to set the initial window background color: {}",
            error
        );
    }
}

/// Whether the main window backdrop must stay fully transparent so the native
/// material shows through the webview: Mica on Windows 11, vibrancy on macOS.
/// Anything opaque would cover the material, so Windows 10 (no Mica) keeps the
/// opaque theme colour instead.
fn window_backdrop_is_transparent() -> bool {
    #[cfg(target_os = "windows")]
    {
        windows_supports_mica()
    }
    #[cfg(target_os = "macos")]
    {
        true
    }
    #[cfg(not(any(target_os = "windows", target_os = "macos")))]
    {
        false
    }
}

/// Mica requires Windows 11 (build 22000+). `RtlGetVersion` reports the real
/// build number, while `GetVersionEx` is shimmed by the application manifest.
#[cfg(target_os = "windows")]
pub(crate) fn windows_supports_mica() -> bool {
    windows_build_number() >= WINDOWS_11_FIRST_BUILD
}

/// Mica Alt (`DWMSBT_TABBEDWINDOW`) needs the system backdrop attribute that
/// shipped with Windows 11 22H2 (build 22621+).
#[cfg(target_os = "windows")]
fn windows_supports_mica_alt() -> bool {
    windows_build_number() >= WINDOWS_11_22H2_BUILD
}

/// Reads the real Windows build number via `RtlGetVersion`.
#[cfg(target_os = "windows")]
fn windows_build_number() -> u32 {
    use windows::Wdk::System::SystemServices::RtlGetVersion;
    use windows::Win32::System::SystemInformation::OSVERSIONINFOW;

    // SAFETY: OSVERSIONINFOW is a plain C struct for which all-zero is a valid
    // value; its size field is set as RtlGetVersion requires before the call.
    let mut info: OSVERSIONINFOW = unsafe { std::mem::zeroed() };
    info.dwOSVersionInfoSize = std::mem::size_of::<OSVERSIONINFOW>() as u32;
    if unsafe { RtlGetVersion(&mut info) }.is_ok() {
        info.dwBuildNumber
    } else {
        0
    }
}

/// Applies the Windows 11 backdrop material directly, logging the outcome:
/// Tauri's config-driven application discards every error silently, which made
/// Mica failures invisible. Mica Alt tints the window with the wallpaper much
/// more strongly than plain Mica; builds 22000-22620 only support the
/// undocumented Mica attribute (1029), as used by `window-vibrancy`.
#[cfg(target_os = "windows")]
pub(crate) fn apply_windows_backdrop(window: &tauri::WebviewWindow) {
    use std::ffi::c_void;
    use windows::Win32::Foundation::HWND;
    use windows::Win32::Graphics::Dwm::{
        DwmSetWindowAttribute, DWMSBT_TABBEDWINDOW, DWMWA_SYSTEMBACKDROP_TYPE, DWMWINDOWATTRIBUTE,
        DWM_SYSTEMBACKDROP_TYPE,
    };

    const DWMWA_MICA_EFFECT: DWMWINDOWATTRIBUTE = DWMWINDOWATTRIBUTE(1029);
    const MICA_EFFECT_ON: u32 = 1;
    const PLAIN_MICA: &str = "Mica";
    const MICA_ALT: &str = "Mica Alt";

    let material = if windows_supports_mica_alt() {
        MICA_ALT
    } else {
        PLAIN_MICA
    };

    let result = window
        .hwnd()
        .map_err(|error| error.to_string())
        .and_then(|hwnd| {
            let hwnd = HWND(hwnd.0);
            if windows_supports_mica_alt() {
                // SAFETY: hwnd is a valid top-level window handle and both the
                // attribute constant and the value type match the DWM contract.
                let backdrop = DWMSBT_TABBEDWINDOW;
                unsafe {
                    DwmSetWindowAttribute(
                        hwnd,
                        DWMWA_SYSTEMBACKDROP_TYPE,
                        std::ptr::from_ref(&backdrop).cast::<c_void>(),
                        std::mem::size_of::<DWM_SYSTEMBACKDROP_TYPE>() as u32,
                    )
                }
                .map_err(|error| error.to_string())
            } else if windows_supports_mica() {
                // SAFETY: hwnd is a valid top-level window handle; attribute
                // 1029 takes a BOOL-like u32 value.
                let enable = MICA_EFFECT_ON;
                unsafe {
                    DwmSetWindowAttribute(
                        hwnd,
                        DWMWA_MICA_EFFECT,
                        std::ptr::from_ref(&enable).cast::<c_void>(),
                        std::mem::size_of::<u32>() as u32,
                    )
                }
                .map_err(|error| error.to_string())
            } else {
                Err("Windows 10 has no Mica material".to_string())
            }
        });

    match result {
        Ok(()) => log::info!(
            "Applied the {material} backdrop to the main window (Windows build {})",
            windows_build_number()
        ),
        Err(error) => log::warn!("Failed to apply the {material} backdrop: {error}"),
    }
}

/// Windows 11 draws a frameless window with square corners. Asking DWM for
/// rounded corners restores them; builds that ignore the attribute just return
/// an error, which is only logged.
#[cfg(target_os = "windows")]
pub(crate) fn apply_windows_corner_preference(window: &tauri::WebviewWindow) {
    use std::ffi::c_void;
    use windows::Win32::Foundation::HWND;
    use windows::Win32::Graphics::Dwm::{
        DwmSetWindowAttribute, DWMWA_WINDOW_CORNER_PREFERENCE, DWMWCP_ROUND,
        DWM_WINDOW_CORNER_PREFERENCE,
    };

    let result = window
        .hwnd()
        .map_err(|error| error.to_string())
        .and_then(|hwnd| {
            let hwnd = HWND(hwnd.0);
            let preference: DWM_WINDOW_CORNER_PREFERENCE = DWMWCP_ROUND;
            unsafe {
                DwmSetWindowAttribute(
                    hwnd,
                    DWMWA_WINDOW_CORNER_PREFERENCE,
                    std::ptr::from_ref(&preference).cast::<c_void>(),
                    std::mem::size_of::<DWM_WINDOW_CORNER_PREFERENCE>() as u32,
                )
            }
            .map_err(|error| error.to_string())
        });

    if let Err(error) = result {
        log::warn!("Failed to round the main window corners: {}", error);
    } else {
        log::info!("Rounded the main window corners (DWMWCP_ROUND)");
    }
}

pub(crate) fn should_start_hidden() -> bool {
    let launched_from_autostart = std::env::args_os().any(|arg| arg == "--autostart");
    launched_from_autostart
        && load_config()
            .map(|config| config.autostart_minimize_to_tray)
            .unwrap_or(false)
}

fn hide_window_for_autostart(app: &tauri::App) {
    if !should_start_hidden() {
        return;
    }

    if let Some(main_window) = app.get_webview_window("main") {
        let _ = main_window.hide();
    }
}

fn main_window_unavailable_error() -> tauri::Error {
    tauri::Error::Io(std::io::Error::new(
        std::io::ErrorKind::NotFound,
        "main window is unavailable",
    ))
}

fn show_main_window_now(app: &tauri::AppHandle) -> tauri::Result<()> {
    let window = app
        .get_webview_window("main")
        .ok_or_else(main_window_unavailable_error)?;

    let _ = window.unminimize();
    window.show()?;
    if let Err(error) = window.set_focus() {
        log::warn!("Failed to focus the main window: {}", error);
    }

    Ok(())
}

/// Reveals the main window once the frontend has signaled it is ready.
///
/// A pending show request from the tray, single-instance activation, or a
/// recreated window overrides the autostart minimize-to-tray policy.
pub(crate) fn reveal_main_window(app: &tauri::AppHandle) -> tauri::Result<RevealOutcome> {
    let state = app.state::<StartupWindowState>();
    if should_start_hidden() && !state.is_show_pending() {
        return Ok(RevealOutcome::HiddenByAutostart);
    }

    show_main_window_now(app)?;
    state.clear_show_pending();
    Ok(RevealOutcome::Shown)
}

/// Handles a user-initiated activation such as the tray icon or a second launch.
pub(crate) fn request_show_main_window(app: &tauri::AppHandle) {
    crate::tray_panel::hide_if_visible(app);
    let state = app.state::<StartupWindowState>();
    state.request_show();

    if !state.can_reveal_now() {
        return;
    }

    match show_main_window_now(app) {
        Ok(()) => state.clear_show_pending(),
        Err(error) => log::warn!("Failed to show the main window on request: {}", error),
    }
}

/// Reveals the main window for an explicit user gesture coming from the
/// frontend (tray panel "open" actions).
///
/// Unlike [`reveal_main_window`] this always overrides the autostart
/// minimize-to-tray policy, because a pending show request is registered
/// first.
pub(crate) fn show_main_window_from_user(app: &tauri::AppHandle) -> tauri::Result<RevealOutcome> {
    app.state::<StartupWindowState>().request_show();
    reveal_main_window(app)
}

pub(crate) fn mark_frontend_ready(app: &tauri::AppHandle) {
    app.state::<StartupWindowState>().mark_frontend_ready();
}

pub(crate) fn mark_startup_hidden(app: &tauri::AppHandle) {
    app.state::<StartupWindowState>().mark_startup_hidden();
}

pub(crate) fn prepare_recreated_window(app: &tauri::AppHandle) {
    app.state::<StartupWindowState>().prepare_recreated_window();
}

pub(crate) fn spawn_window_show_fallback(app_handle: tauri::AppHandle) {
    tauri::async_runtime::spawn(async move {
        tokio::time::sleep(WINDOW_SHOW_FALLBACK_DELAY).await;

        let state = app_handle.state::<StartupWindowState>();
        if state.is_startup_handled() {
            return;
        }

        log::warn!(
            "Frontend did not signal readiness within {:?}; showing the main window",
            WINDOW_SHOW_FALLBACK_DELAY
        );

        for attempt in 1..=WINDOW_SHOW_MAX_ATTEMPTS {
            match reveal_main_window(&app_handle) {
                Ok(RevealOutcome::Shown) => {
                    state.mark_frontend_ready();
                    return;
                }
                Ok(RevealOutcome::HiddenByAutostart) => return,
                Err(error) => {
                    log::warn!(
                        "Failed to show the main window during fallback (attempt {}/{}): {}",
                        attempt,
                        WINDOW_SHOW_MAX_ATTEMPTS,
                        error
                    );
                    if attempt < WINDOW_SHOW_MAX_ATTEMPTS {
                        tokio::time::sleep(WINDOW_SHOW_RETRY_DELAY).await;
                    }
                }
            }
        }

        log::error!(
            "Failed to show the main window after {} fallback attempts",
            WINDOW_SHOW_MAX_ATTEMPTS
        );
    });
}

fn spawn_event_forwarder(app: &tauri::App) {
    let app_handle = app.handle().clone();
    let state: tauri::State<'_, AppState> = app.state();
    let pm = state.process_manager.clone();
    let mut rx = pm.subscribe_runtime_events();

    tauri::async_runtime::spawn(async move {
        loop {
            match rx.recv().await {
                Ok(_event) => {
                    let pm_clone = pm.clone();
                    match tokio::task::spawn_blocking(move || {
                        commands::build_instances_snapshot_with(&pm_clone, load_manifest)
                    })
                    .await
                    {
                        Ok(Ok(snapshot)) => {
                            let _ = app_handle.emit("instances-snapshot", &snapshot);
                            crate::tray::sync_tray_menu(&app_handle, &snapshot.instances);
                        }
                        Ok(Err(e)) => {
                            log::warn!("Failed to build instances snapshot for event: {}", e);
                        }
                        Err(e) => {
                            log::warn!("Snapshot task panicked: {}", e);
                        }
                    }
                }
                Err(tokio::sync::broadcast::error::RecvError::Lagged(skipped)) => {
                    log::warn!("Runtime event listener lagged, skipped {} events", skipped);
                }
                Err(tokio::sync::broadcast::error::RecvError::Closed) => break,
            }
        }
    });
}

fn spawn_log_forwarder(app: &tauri::App) {
    let app_handle = app.handle().clone();
    let mut log_rx = log_channel::get_log_sender().subscribe();

    tauri::async_runtime::spawn(async move {
        loop {
            match log_rx.recv().await {
                Ok(entry) => {
                    let _ = app_handle.emit("log-entry", entry);
                }
                Err(tokio::sync::broadcast::error::RecvError::Lagged(_)) => {}
                Err(tokio::sync::broadcast::error::RecvError::Closed) => break,
            }
        }
    });
}

fn spawn_log_persister() {
    let rx = log_channel::get_log_sender().subscribe();
    tauri::async_runtime::spawn(crate::utils::log_persist::run_persister(rx));
}

fn spawn_resource_alert_forwarder(app: &tauri::App) {
    let app_handle = app.handle().clone();
    let state: tauri::State<'_, AppState> = app.state();
    let pm = state.process_manager.clone();
    let mut rx = pm.subscribe_resource_alerts();

    tauri::async_runtime::spawn(async move {
        loop {
            match rx.recv().await {
                Ok(alert) => {
                    let _ = app_handle.emit("resource-alert", &alert);
                    crate::notify::notify_resource_alert(&app_handle, &alert);
                }
                Err(tokio::sync::broadcast::error::RecvError::Lagged(skipped)) => {
                    log::warn!("Resource alert listener lagged, skipped {} events", skipped);
                }
                Err(tokio::sync::broadcast::error::RecvError::Closed) => break,
            }
        }
    });
}

fn restore_instances(app: &tauri::App) {
    if let (Ok(cfg), Ok(manifest)) = (load_config(), load_manifest()) {
        if cfg.persist_instance_state && !manifest.tracked_instances_snapshot.is_empty() {
            let ids = manifest.tracked_instances_snapshot.clone();
            let restore_handle = app.handle().clone();
            let state: tauri::State<'_, AppState> = app.state();
            let pm = state.process_manager.clone();

            tauri::async_runtime::spawn(async move {
                for id in &ids {
                    log::info!("Restoring instance: {}", id);
                    if let Err(e) = pm.start_instance(id, restore_handle.clone()).await {
                        log::error!("Failed to restore instance {}: {:?}", id, e);
                    }
                }
                // Clear the snapshot after restoration attempt
                let _ = with_manifest_mut(|manifest| {
                    manifest.tracked_instances_snapshot.clear();
                    Ok(())
                });
            });
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn webui_session_bridge_script_trusts_dev_origin_only_in_debug_builds() {
        let script = webui_session_bridge_script();

        // The build-mode-specific array must replace the placeholder; a
        // leftover token is a ReferenceError inside the WebUI frame.
        let mut expected = LAUNCHER_ORIGINS.to_vec();
        if !cfg!(debug_assertions) {
            expected.retain(|origin| *origin != "http://localhost:1420");
        }
        let literals: Vec<String> = expected
            .iter()
            .map(|origin| format!("{origin:?}"))
            .collect();
        assert!(
            script.contains(&format!("var ALLOWED_ORIGINS = [{}];", literals.join(", "))),
            "unexpected trusted origins in bridge script: {script}"
        );
    }
}
