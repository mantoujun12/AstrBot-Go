use std::sync::atomic::{AtomicBool, AtomicU32, Ordering};
use std::sync::{Mutex, PoisonError};
use std::time::{Duration, Instant};

use tauri::{
    AppHandle, Emitter as _, LogicalSize, Manager as _, PhysicalPosition, PhysicalSize, WebviewUrl,
    WebviewWindow, WebviewWindowBuilder,
};

use crate::config::{load_config, with_config_mut, TrayStyle};

pub const PANEL_LABEL: &str = "tray-panel";

/// The card is 360 logical pixels wide; the window adds 6px of transparent
/// padding on each side so the CSS shadow is not clipped by the window edge.
const PANEL_WIDTH: f64 = 372.0;
const PANEL_MIN_HEIGHT: f64 = 160.0;
const PANEL_MAX_HEIGHT: f64 = 600.0;
const PANEL_DEFAULT_HEIGHT: f64 = 320.0;
const PANEL_GAP: f64 = 8.0;
const PANEL_MARGIN: f64 = 8.0;
/// A click on the tray icon blurs the panel before the tray event arrives.
/// Ignoring a toggle right after that blur keeps the click from reopening it.
const REOPEN_GUARD: Duration = Duration::from_millis(300);

/// Toggle/hide/ready transitions share one mutex so a queued request can
/// neither race a hide nor be lost between the readiness check and the queue
/// consumption.
struct Gate {
    ready: bool,
    /// Tray clicks that arrived before the page was ready. Parity decides the
    /// replayed outcome: odd → show, even → stay hidden.
    pending_toggles: u32,
    last_blur_hide: Option<Instant>,
}

pub struct TrayPanelState {
    visible: AtomicBool,
    height: AtomicU32,
    /// Placement anchor of the current visible session. Captured when the
    /// panel opens and kept until it hides, so a taskbar that auto-hides,
    /// restarts, or re-lays out its icons cannot drag the open panel to a new
    /// position when its height changes.
    session: Mutex<Option<SessionAnchor>>,
    gate: Mutex<Gate>,
}

impl TrayPanelState {
    /// Copies the anchor without holding the lock any longer: never call this
    /// while holding `gate`, and never take `gate` while holding `session`.
    fn session_anchor(&self) -> Option<SessionAnchor> {
        *self.session.lock().unwrap_or_else(PoisonError::into_inner)
    }

    fn set_session_anchor(&self, anchor: Option<SessionAnchor>) {
        *self.session.lock().unwrap_or_else(PoisonError::into_inner) = anchor;
    }
}

impl Default for TrayPanelState {
    fn default() -> Self {
        Self {
            visible: AtomicBool::new(false),
            height: AtomicU32::new(PANEL_DEFAULT_HEIGHT as u32),
            session: Mutex::new(None),
            gate: Mutex::new(Gate {
                ready: false,
                pending_toggles: 0,
                last_blur_hide: None,
            }),
        }
    }
}

/// Where the panel is anchored for one visible session, in physical pixels.
#[derive(Clone, Copy)]
enum SessionAnchor {
    /// The tray icon rectangle, work area, and scale read when the panel
    /// opened.
    Tray(Anchor),
    /// No tray rectangle was available, so the panel uses the primary work
    /// area read when it opened. Freezing it keeps later height reports from
    /// following a work area that changed in the meantime.
    WorkArea { work: Span, scale: f64 },
}

impl SessionAnchor {
    fn placement(self, requested_height: f64) -> Placement {
        match self {
            Self::Tray(anchor) => {
                placement_for(anchor.tray, anchor.work, anchor.scale, requested_height)
            }
            Self::WorkArea { work, scale } => placement_in_work_area(work, scale, requested_height),
        }
    }
}

#[derive(Clone, Copy)]
struct Anchor {
    tray: Span,
    work: Span,
    scale: f64,
}

#[derive(Clone, Copy)]
struct Placement {
    x: i32,
    y: i32,
    height: f64,
}

pub fn prewarm(app: &AppHandle) {
    if crate::tray::current_style(app) != TrayStyle::Panel {
        return;
    }
    if let Err(error) = ensure_panel(app) {
        log::warn!("Failed to create the tray panel window: {}", error);
    }
}

pub fn ensure_panel(app: &AppHandle) -> tauri::Result<WebviewWindow> {
    if let Some(window) = app.get_webview_window(PANEL_LABEL) {
        return Ok(window);
    }

    restore_configured_height(app);
    let height = app.state::<TrayPanelState>().height.load(Ordering::Relaxed) as f64;

    let window = WebviewWindowBuilder::new(
        app,
        PANEL_LABEL,
        WebviewUrl::App("src/tray/tray-panel.html".into()),
    )
    .title("AstrBot Go")
    .inner_size(PANEL_WIDTH, height)
    .resizable(false)
    .maximizable(false)
    .minimizable(false)
    .decorations(false)
    // Transparent windows need macOSPrivateApi on macOS (enabled in
    // tauri.conf.json); Linux stays opaque because transparency there depends
    // on the compositor.
    .transparent(cfg!(any(target_os = "windows", target_os = "macos")))
    // The native shadow follows the window rectangle rather than the
    // rounded card, which leaves a ghost outline around the transparent
    // padding. The card draws its own CSS shadow instead.
    .shadow(false)
    .always_on_top(true)
    .skip_taskbar(true)
    .focused(false)
    .visible(false)
    .build()?;

    // Transparent windows need an alpha-0 clear color, otherwise the 6px
    // padding and the rounded corners paint as a solid block. Linux keeps the
    // default background because its window stays opaque.
    #[cfg(any(target_os = "windows", target_os = "macos"))]
    if let Err(error) = window.set_background_color(Some(tauri::window::Color(0, 0, 0, 0))) {
        log::warn!("Failed to set the tray panel background: {}", error);
    }

    Ok(window)
}

/// Restores the height the panel reported last run. The window-state plugin
/// is denied for this window, so the height is persisted in the config.
fn restore_configured_height(app: &AppHandle) {
    let Ok(config) = load_config() else {
        return;
    };
    let Some(height) = config.tray_panel_height else {
        return;
    };
    if !height.is_finite() {
        return;
    }
    let clamped = height.clamp(PANEL_MIN_HEIGHT, PANEL_MAX_HEIGHT);
    app.state::<TrayPanelState>()
        .height
        .store(clamped.round() as u32, Ordering::Relaxed);
}

fn persist_height(height: f64) {
    if let Err(error) = with_config_mut(move |config| {
        config.tray_panel_height = Some(height);
        Ok(())
    }) {
        log::warn!("Failed to persist the tray panel height: {}", error);
    }
}

pub fn toggle_if_panel(app: &AppHandle) {
    if crate::tray::current_style(app) != TrayStyle::Panel {
        return;
    }
    toggle(app);
}

fn toggle(app: &AppHandle) {
    let window = match ensure_panel(app) {
        Ok(window) => window,
        Err(error) => {
            log::warn!("Failed to open the tray panel: {}", error);
            return;
        }
    };

    if window.is_visible().unwrap_or(false) {
        hide_panel(app);
        return;
    }

    let state = app.state::<TrayPanelState>();
    let mut gate = state.gate.lock().unwrap_or_else(PoisonError::into_inner);
    if matches!(gate.last_blur_hide, Some(at) if at.elapsed() < REOPEN_GUARD) {
        gate.last_blur_hide = None;
        drop(gate);
        return;
    }
    // The webview may still be loading its page when the user clicks the
    // tray icon right after startup; queue the click instead of showing a
    // half-styled panel. Parity keeps double-clicks from reopening.
    if !gate.ready {
        gate.pending_toggles = gate.pending_toggles.wrapping_add(1);
        drop(gate);
        return;
    }
    drop(gate);

    show_panel(app, &window);
}

/// The webview calls this once its page is fully loaded. Toggle clicks queued
/// while the page was loading are replayed here by parity, so the panel only
/// ever appears with finished styles and only while the panel style is active.
/// The gate is held across `show_panel` so a concurrent hide cannot win the
/// decision and then lose the race.
#[allow(clippy::significant_drop_tightening)] // the lock must span `show_panel`
pub fn mark_ready(app: &AppHandle) {
    let state = app.state::<TrayPanelState>();
    let mut gate = state.gate.lock().unwrap_or_else(PoisonError::into_inner);
    gate.ready = true;
    let queued = gate.pending_toggles % 2 == 1;
    gate.pending_toggles = 0;
    if !queued || crate::tray::current_style(app) != TrayStyle::Panel {
        return;
    }
    let Some(window) = app.get_webview_window(PANEL_LABEL) else {
        return;
    };
    if window.is_visible().unwrap_or(false) {
        return;
    }
    gate.last_blur_hide = None;
    show_panel(app, &window);
}

pub fn hide_panel(app: &AppHandle) {
    let state = app.state::<TrayPanelState>();
    state.set_session_anchor(None);
    let mut gate = state.gate.lock().unwrap_or_else(PoisonError::into_inner);
    gate.pending_toggles = 0;
    state.visible.store(false, Ordering::Release);
    drop(gate);
    if let Some(window) = app.get_webview_window(PANEL_LABEL) {
        if let Err(error) = window.hide() {
            log::warn!("Failed to hide the tray panel: {}", error);
        }
    }
}

pub fn hide_if_visible(app: &AppHandle) {
    let state = app.state::<TrayPanelState>();
    if state.visible.load(Ordering::Acquire) {
        hide_panel(app);
    }
}

/// Called from the window event handler when the panel loses focus.
pub fn handle_blur(window: &tauri::Window) {
    let app = window.app_handle();
    let state = app.state::<TrayPanelState>();
    if !state.visible.swap(false, Ordering::AcqRel) {
        return;
    }

    if let Err(error) = window.hide() {
        log::warn!("Failed to hide the tray panel: {}", error);
    }
    state.set_session_anchor(None);
    let mut gate = state.gate.lock().unwrap_or_else(PoisonError::into_inner);
    gate.pending_toggles = 0;
    gate.last_blur_hide = Some(Instant::now());
}

pub fn set_height(app: &AppHandle, height: f64) {
    if !height.is_finite() {
        return;
    }
    let clamped = height.clamp(PANEL_MIN_HEIGHT, PANEL_MAX_HEIGHT);
    let rounded = clamped.round() as u32;
    let state = app.state::<TrayPanelState>();
    let previous = state.height.swap(rounded, Ordering::Relaxed);

    // The panel reports its height whenever its content grows or shrinks, so
    // only persist real changes to avoid rewriting the config on every report.
    if previous.abs_diff(rounded) >= 1 {
        persist_height(f64::from(rounded));
    }

    // Apply immediately while visible so the panel can shrink after loading.
    let Some(window) = app.get_webview_window(PANEL_LABEL) else {
        return;
    };
    if !window.is_visible().unwrap_or(false) {
        return;
    }
    // Reuse the anchor captured when the panel opened: the resize must not
    // follow a tray icon or work area that changed in the meantime.
    let session = state.session_anchor();
    if let Some(session) = session {
        apply_placement(&window, session.placement(clamped));
    }
}

fn apply_placement(window: &WebviewWindow, placement: Placement) {
    if let Err(error) = window.set_size(LogicalSize::new(PANEL_WIDTH, placement.height)) {
        log::warn!("Failed to resize the tray panel: {}", error);
    }
    if let Err(error) = window.set_position(PhysicalPosition::new(placement.x, placement.y)) {
        log::warn!("Failed to position the tray panel: {}", error);
    }
}

fn show_panel(app: &AppHandle, window: &WebviewWindow) {
    let state = app.state::<TrayPanelState>();
    let height = state.height.load(Ordering::Relaxed) as f64;

    // Freeze the anchor for this visible session before the first placement.
    let session = session_anchor_for(app);
    state.set_session_anchor(session);
    if let Some(session) = session {
        apply_placement(window, session.placement(height));
    }

    if let Err(error) = window.show() {
        log::warn!("Failed to show the tray panel: {}", error);
        return;
    }

    state.visible.store(true, Ordering::Release);

    if let Err(error) = window.set_focus() {
        log::warn!("Failed to focus the tray panel: {}", error);
    }
    if let Err(error) = app.emit("tray-panel-shown", ()) {
        log::warn!("Failed to notify the tray panel: {}", error);
    }
}

/// Clamp the requested panel height to the monitor work area (in CSS pixels),
/// respecting the panel's configured bounds.
fn clamp_panel_height(
    requested_height: f64,
    top: f64,
    bottom: f64,
    margin_px: f64,
    scale: f64,
) -> f64 {
    let available_height = (bottom - top - margin_px * 2.0) / scale;
    requested_height
        .clamp(PANEL_MIN_HEIGHT, PANEL_MAX_HEIGHT)
        .min(available_height)
        .max(PANEL_MIN_HEIGHT)
}

/// Resolves the anchor of a visible session exactly once, when the panel
/// opens. The tray icon wins; without a rectangle the primary work area is
/// frozen instead of being re-read on every height report.
fn session_anchor_for(app: &AppHandle) -> Option<SessionAnchor> {
    if let Some(anchor) = anchor_for(app) {
        return Some(SessionAnchor::Tray(anchor));
    }
    let monitor = app.primary_monitor().ok().flatten()?;
    Some(SessionAnchor::WorkArea {
        work: Span::from_monitor(&monitor),
        scale: monitor.scale_factor(),
    })
}

/// Reads the tray icon rectangle, its monitor, and the work area once.
fn anchor_for(app: &AppHandle) -> Option<Anchor> {
    let tray = app.tray_by_id(crate::tray::TRAY_ID)?;
    let rect = tray.rect().ok().flatten()?;
    let (monitor, position, size) = monitor_and_rect(app, &rect)?;
    Some(Anchor {
        tray: Span::tray(position, size),
        work: Span::from_monitor(&monitor),
        scale: monitor.scale_factor(),
    })
}

/// Axis-aligned rectangle in physical pixels.
#[derive(Clone, Copy)]
struct Span {
    left: f64,
    top: f64,
    right: f64,
    bottom: f64,
}

impl Span {
    fn from_monitor(monitor: &tauri::Monitor) -> Self {
        let work = monitor.work_area();
        let left = f64::from(work.position.x);
        let top = f64::from(work.position.y);
        Self {
            left,
            top,
            right: left + f64::from(work.size.width),
            bottom: top + f64::from(work.size.height),
        }
    }

    fn tray(position: PhysicalPosition<f64>, size: PhysicalSize<f64>) -> Self {
        Self {
            left: position.x,
            top: position.y,
            right: position.x + size.width,
            bottom: position.y + size.height,
        }
    }
}

/// Places the panel on the side of the tray icon that faces the nearest work
/// area edge and centers it on the icon along the other axis.
///
/// The anchored side keeps `PANEL_GAP` to the icon rectangle, so changing only
/// the requested height grows or shrinks the panel away from the icon instead
/// of moving it.
fn placement_for(tray: Span, work: Span, scale: f64, requested_height: f64) -> Placement {
    let width_px = PANEL_WIDTH * scale;
    let gap_px = PANEL_GAP * scale;
    let margin_px = PANEL_MARGIN * scale;
    let height = clamp_panel_height(requested_height, work.top, work.bottom, margin_px, scale);
    let height_px = height * scale;

    let distance_top = (tray.top - work.top).max(0.0);
    let distance_bottom = (work.bottom - tray.bottom).max(0.0);
    let distance_left = (tray.left - work.left).max(0.0);
    let distance_right = (work.right - tray.right).max(0.0);

    let (x, y) = if distance_bottom <= distance_top
        && distance_bottom <= distance_left
        && distance_bottom <= distance_right
    {
        // Taskbar at the bottom: open above the tray icon.
        (
            tray.left + (tray.right - tray.left) / 2.0 - width_px / 2.0,
            tray.top - height_px - gap_px,
        )
    } else if distance_top <= distance_left && distance_top <= distance_right {
        (
            tray.left + (tray.right - tray.left) / 2.0 - width_px / 2.0,
            tray.bottom + gap_px,
        )
    } else if distance_left <= distance_right {
        (
            tray.right + gap_px,
            tray.top + (tray.bottom - tray.top) / 2.0 - height_px / 2.0,
        )
    } else {
        (
            tray.left - width_px - gap_px,
            tray.top + (tray.bottom - tray.top) / 2.0 - height_px / 2.0,
        )
    };

    let max_x = (work.right - width_px - margin_px).max(work.left + margin_px);
    let max_y = (work.bottom - height_px - margin_px).max(work.top + margin_px);
    Placement {
        x: x.clamp(work.left + margin_px, max_x).round() as i32,
        y: y.clamp(work.top + margin_px, max_y).round() as i32,
        height,
    }
}

/// Places the panel in the bottom-right corner of a frozen work area. Used when
/// no tray rectangle is available, so a work area that changes while the panel
/// is open cannot move it.
fn placement_in_work_area(work: Span, scale: f64, requested_height: f64) -> Placement {
    let width_px = PANEL_WIDTH * scale;
    let margin_px = PANEL_MARGIN * scale;
    let height = clamp_panel_height(requested_height, work.top, work.bottom, margin_px, scale);
    let height_px = height * scale;

    let x = (work.right - width_px - margin_px).max(work.left + margin_px);
    let y = (work.bottom - height_px - margin_px).max(work.top + margin_px);
    Placement {
        x: x.round() as i32,
        y: y.round() as i32,
        height,
    }
}

/// Locates the monitor whose work area contains the tray rectangle center when
/// the rectangle is converted with `scale`.
fn probe_monitor(app: &AppHandle, rect: &tauri::Rect, scale: f64) -> Option<tauri::Monitor> {
    let position = rect.position.to_physical::<f64>(scale);
    let size = rect.size.to_physical::<f64>(scale);
    app.monitor_from_point(
        position.x + size.width / 2.0,
        position.y + size.height / 2.0,
    )
    .ok()
    .flatten()
}

/// Resolves the monitor the tray icon lives on together with its rectangle in
/// physical pixels.
///
/// Tray rectangles are reported in logical or physical units depending on the
/// platform, and converting a logical rect with the primary monitor's scale
/// selects the wrong monitor when the tray sits on a display with a different
/// scale factor. The rect is therefore re-converted with the scale of the
/// monitor it resolves to until the monitor stops changing.
fn monitor_and_rect(
    app: &AppHandle,
    rect: &tauri::Rect,
) -> Option<(tauri::Monitor, PhysicalPosition<f64>, PhysicalSize<f64>)> {
    let mut scale = app
        .primary_monitor()
        .ok()
        .flatten()
        .map(|monitor| monitor.scale_factor())
        .unwrap_or(1.0);
    let mut monitor =
        probe_monitor(app, rect, scale).or_else(|| app.primary_monitor().ok().flatten())?;

    for _ in 0..3 {
        let monitor_scale = monitor.scale_factor();
        if monitor_scale == scale {
            break;
        }
        scale = monitor_scale;
        match probe_monitor(app, rect, scale) {
            Some(next) => monitor = next,
            None => break,
        }
    }

    let scale = monitor.scale_factor();
    let position = rect.position.to_physical::<f64>(scale);
    let size = rect.size.to_physical::<f64>(scale);
    Some((monitor, position, size))
}

#[cfg(test)]
mod tests {
    use super::*;

    fn span(left: f64, top: f64, right: f64, bottom: f64) -> Span {
        Span {
            left,
            top,
            right,
            bottom,
        }
    }

    fn tray_at(x: f64, y: f64, width: f64, height: f64) -> Span {
        span(x, y, x + width, y + height)
    }

    #[test]
    fn height_changes_keep_the_gap_to_the_tray_icon() {
        // Measured on a 200% display: the tray icon sits at the bottom edge.
        let scale = 2.0;
        let tray = tray_at(2700.0, 1904.0, 64.0, 96.0);
        let work = span(0.0, 0.0, 3200.0, 1904.0);
        let icon_center = 2700.0 + 32.0;

        for requested in [200.0, 300.0, 480.0] {
            let placement = placement_for(tray, work, scale, requested);
            assert_eq!(placement.height, requested);
            assert_eq!(
                f64::from(placement.y) + placement.height * scale,
                1904.0 - PANEL_GAP * scale
            );
            assert_eq!(
                f64::from(placement.x) + PANEL_WIDTH * scale / 2.0,
                icon_center
            );
        }
    }

    #[test]
    fn a_taller_panel_grows_away_from_a_bottom_taskbar() {
        let work = span(0.0, 0.0, 1600.0, 952.0);
        let tray = tray_at(1390.0, 952.0, 32.0, 32.0);

        let short = placement_for(tray, work, 1.0, 160.0);
        let tall = placement_for(tray, work, 1.0, 458.0);

        assert_eq!(f64::from(short.y) + short.height, 952.0 - PANEL_GAP);
        assert_eq!(f64::from(tall.y) + tall.height, 952.0 - PANEL_GAP);
        assert!(tall.y < short.y);
        assert_eq!(short.x, tall.x);
    }

    #[test]
    fn a_panel_too_tall_for_the_work_area_is_clamped_inside_it() {
        let work = span(0.0, 0.0, 1600.0, 400.0);
        let tray = tray_at(100.0, 380.0, 32.0, 20.0);

        let placement = placement_for(tray, work, 1.0, 600.0);

        // The available height keeps one margin above and below the panel.
        assert_eq!(placement.height, 400.0 - PANEL_MARGIN * 2.0);
        assert_eq!(f64::from(placement.y), PANEL_MARGIN);
        assert_eq!(
            f64::from(placement.y) + placement.height,
            400.0 - PANEL_MARGIN
        );
    }

    #[test]
    fn the_work_area_anchor_keeps_its_corner_margins() {
        let work = span(0.0, 0.0, 1600.0, 952.0);

        for requested in [200.0, 500.0] {
            let placement = placement_in_work_area(work, 1.0, requested);
            assert_eq!(f64::from(placement.x) + PANEL_WIDTH + PANEL_MARGIN, 1600.0);
            assert_eq!(
                f64::from(placement.y) + placement.height + PANEL_MARGIN,
                952.0
            );
        }
    }

    #[test]
    fn a_side_taskbar_keeps_the_gap_to_the_icon_on_the_facing_edge() {
        let work = span(0.0, 0.0, 1600.0, 1000.0);
        let tray = tray_at(1570.0, 500.0, 20.0, 20.0);

        let placement = placement_for(tray, work, 1.0, 320.0);

        assert_eq!(f64::from(placement.x) + PANEL_WIDTH + PANEL_GAP, tray.left);
        assert_eq!(
            f64::from(placement.y) + placement.height / 2.0,
            tray.top + 10.0
        );
    }
}
