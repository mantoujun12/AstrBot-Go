//! OS notification dispatch.
//!
//! Every notification is triggered from Rust (the frontend only flips the
//! config switches, so no JS notification permission is granted) and passes
//! the same gate: the master switch, the per-category switch, and — for
//! completions only — the main window being hidden or unfocused. Failures to
//! show a notification are logged and swallowed; they must never fail the
//! operation that triggered them.
//!
//! # Attribution (tauri-plugin-notification 2.8 desktop behavior)
//!
//! - Windows, NSIS install: the plugin tags toasts with the bundle identifier
//!   as the AppUserModelID, and the installer writes the same AUMID onto the
//!   Start Menu/Desktop shortcuts (`SetLnkAppUserModelId` in tauri-bundler),
//!   so banners show the app name and icon. Shortcut-less installs (`/NS`)
//!   behave like the portable case below.
//! - Windows, `tauri dev` (`target\debug|release`): the plugin leaves the
//!   AUMID unset and notify-rust falls back to the PowerShell AUMID, so
//!   banners appear as "Windows PowerShell". Accepted plugin limitation: we
//!   do not create shortcuts or set a process AUMID to work around it.
//! - Windows, portable zip: the identifier AUMID has no registered shortcut,
//!   so `Show` succeeds without a banner and the toast only lands in the
//!   notification history (verified on Windows 11 build 26300). On machines
//!   that also have the NSIS install, its shortcut makes banners work.
//! - macOS: `tauri dev` builds (no `custom-protocol` feature) attribute to
//!   `com.apple.Terminal` because an unbundled binary cannot own
//!   notifications; `tauri build` bundles attribute to the app identifier.
//! - Linux: the plugin sends the executable name (`astrbot-go`) as app name
//!   and icon; deb/AppImage packages install the matching hicolor icon and
//!   desktop file, dev builds show a generic icon.

use tauri::{AppHandle, Manager as _};
use tauri_plugin_notification::NotificationExt as _;

use crate::config::{load_config, load_manifest, AppConfig};
use crate::i18n::current_locale;
use crate::process::{InstanceRestartEvent, ResourceAlertEvent, LAUNCH_FAILURE_REASON_PREFIX};
use crate::scheduler::ScheduledJob;
use crate::tasks::{TaskRecord, TaskStatus};
use crate::utils::log_redact;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub(crate) enum NotificationCategory {
    /// Resource threshold alerts and unexpected instance exits.
    Alert,
    /// Task, scheduled-job, and launcher-update completions.
    Completion,
}

/// The notification switches resolved from the app config.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub(crate) struct NotificationGate {
    master: bool,
    alerts: bool,
    completions: bool,
}

impl NotificationGate {
    fn from_config(config: &AppConfig) -> Self {
        Self {
            master: config.notifications_enabled,
            alerts: config.notification_alerts_enabled,
            completions: config.notification_completions_enabled,
        }
    }

    /// Whether a notification of `category` may be shown. `window_active`
    /// means the main window is both visible and focused: alerts always break
    /// through, while completions are only worth an OS notification when the
    /// user is not looking at the window.
    pub(crate) fn allows(&self, category: NotificationCategory, window_active: bool) -> bool {
        if !self.master {
            return false;
        }
        match category {
            NotificationCategory::Alert => self.alerts,
            NotificationCategory::Completion => self.completions && !window_active,
        }
    }
}

/// Whether the main window is visible and focused right now. A missing window
/// counts as inactive so background completions still notify.
fn main_window_active(app_handle: &AppHandle) -> bool {
    let Some(window) = app_handle.get_webview_window("main") else {
        return false;
    };
    window.is_visible().unwrap_or(false) && window.is_focused().unwrap_or(false)
}

fn current_gate() -> NotificationGate {
    load_config()
        .map(|config| NotificationGate::from_config(&config))
        .unwrap_or_else(|_| NotificationGate::from_config(&AppConfig::default()))
}

/// Show an OS notification when the config gates allow it.
pub(crate) fn notify(
    app_handle: &AppHandle,
    category: NotificationCategory,
    title: String,
    body: String,
) {
    if !current_gate().allows(category, main_window_active(app_handle)) {
        return;
    }
    let builder = app_handle.notification().builder().title(title);
    let builder = if body.is_empty() {
        builder
    } else {
        builder.body(body)
    };
    if let Err(error) = builder.show() {
        log::warn!(
            "Failed to show OS notification: {}",
            log_redact::redact_text(&error.to_string())
        );
    }
}

/// Focus the main window when the user clicks a notification. Registered once
/// during setup, before any notification is shown, so every toast reports its
/// activation. On Windows a click is only reported while the toast is still on
/// screen, not once it moved to the Action Center.
pub(crate) fn register_click_handler(app_handle: &AppHandle) {
    let handle = app_handle.clone();
    if let Err(error) = app_handle.notification().on_action(move |_| {
        crate::setup::request_show_main_window(&handle);
    }) {
        log::warn!("Failed to register the notification click handler: {error}");
    }
}

/// Alert for a resource threshold breach. Alerts ignore the window state: a
/// resource spike matters even while the user is watching the window.
pub(crate) fn notify_resource_alert(app_handle: &AppHandle, alert: &ResourceAlertEvent) {
    let locale = current_locale();
    let instance_name = load_manifest()
        .ok()
        .and_then(|manifest| {
            manifest
                .instances
                .get(&alert.instance_id)
                .map(|instance| instance.name.clone())
        })
        .unwrap_or_else(|| alert.instance_id.clone());
    let (value, threshold) = if alert.metric == "cpu" {
        (
            format!("{:.1}%", alert.value),
            format!("{:.1}%", alert.threshold),
        )
    } else {
        (
            format_byte_size(alert.value),
            format_byte_size(alert.threshold),
        )
    };
    let body = locale.notify_resource_alert_body(
        &instance_name,
        locale.notify_resource_metric(&alert.metric),
        &value,
        &threshold,
    );
    notify(
        app_handle,
        NotificationCategory::Alert,
        locale.notify_resource_alert_title().to_string(),
        body,
    );
}

/// Alert for an unexpected instance exit, honoring the per-instance
/// `auto_restart_notify` switch at the call site.
pub(crate) fn notify_instance_exit(app_handle: &AppHandle, event: &InstanceRestartEvent) {
    let locale = current_locale();
    let restart = if event.will_retry {
        locale.notify_instance_exit_restarting(event.attempt, event.max_retries)
    } else {
        locale.notify_instance_exit_retries_exhausted().to_string()
    };
    // A launch-failure reason embeds the launch error, which can carry user
    // paths; only the monitor's diagnostic reasons are safe to show.
    let detail = if event.reason.starts_with(LAUNCH_FAILURE_REASON_PREFIX) {
        restart
    } else {
        format!("{} · {}", event.reason, restart)
    };
    notify(
        app_handle,
        NotificationCategory::Alert,
        locale.notify_instance_exit_title().to_string(),
        locale.notify_instance_exit_body(&event.instance_name, &detail),
    );
}

/// Completion for a terminal task-center record. Cancelled and interrupted
/// tasks stay silent: the first is the user's own action, the second happens
/// while the app is going away.
pub(crate) fn notify_task_finished(app_handle: &AppHandle, record: &TaskRecord) {
    let succeeded = match record.status {
        TaskStatus::Succeeded => true,
        TaskStatus::Failed => false,
        _ => return,
    };
    let detail = record
        .title_args
        .values()
        .cloned()
        .collect::<Vec<_>>()
        .join(" · ");
    notify(
        app_handle,
        NotificationCategory::Completion,
        current_locale()
            .notify_task_finished_title(record.kind, succeeded)
            .to_string(),
        detail,
    );
}

/// Completion for a scheduled-job run whose action does not pass through the
/// task center (stop instance, clear cache).
pub(crate) fn notify_scheduled_job(app_handle: &AppHandle, job: &ScheduledJob, succeeded: bool) {
    let locale = current_locale();
    notify(
        app_handle,
        NotificationCategory::Completion,
        locale.notify_scheduled_job_title(succeeded).to_string(),
        locale.notify_scheduled_job_body(&job.name, locale.notify_scheduled_action(job.action)),
    );
}

/// Completion for a launcher update check that found a new version.
pub(crate) fn notify_update_available(app_handle: &AppHandle, version: &str) {
    let locale = current_locale();
    notify(
        app_handle,
        NotificationCategory::Completion,
        locale.notify_update_available_title().to_string(),
        locale.notify_update_available_body(version),
    );
}

/// Human-readable byte size for alert bodies (binary units, locale-neutral).
fn format_byte_size(bytes: f64) -> String {
    const GIB: f64 = 1024.0 * 1024.0 * 1024.0;
    const MIB: f64 = 1024.0 * 1024.0;
    const KIB: f64 = 1024.0;
    if bytes >= GIB {
        format!("{:.1} GB", bytes / GIB)
    } else if bytes >= MIB {
        format!("{:.0} MB", bytes / MIB)
    } else if bytes >= KIB {
        format!("{:.0} KB", bytes / KIB)
    } else {
        format!("{bytes:.0} B")
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn gate(master: bool, alerts: bool, completions: bool) -> NotificationGate {
        NotificationGate {
            master,
            alerts,
            completions,
        }
    }

    #[test]
    fn master_switch_silences_every_category() {
        let gate = gate(false, true, true);
        assert!(!gate.allows(NotificationCategory::Alert, false));
        assert!(!gate.allows(NotificationCategory::Alert, true));
        assert!(!gate.allows(NotificationCategory::Completion, false));
        assert!(!gate.allows(NotificationCategory::Completion, true));
    }

    #[test]
    fn category_switch_silences_only_its_category() {
        let no_alerts = gate(true, false, true);
        assert!(!no_alerts.allows(NotificationCategory::Alert, false));
        assert!(no_alerts.allows(NotificationCategory::Completion, false));

        let no_completions = gate(true, true, false);
        assert!(no_completions.allows(NotificationCategory::Alert, true));
        assert!(!no_completions.allows(NotificationCategory::Completion, false));
    }

    #[test]
    fn completions_require_an_inactive_window_but_alerts_do_not() {
        let gate = gate(true, true, true);
        assert!(gate.allows(NotificationCategory::Alert, true));
        assert!(gate.allows(NotificationCategory::Alert, false));
        assert!(!gate.allows(NotificationCategory::Completion, true));
        assert!(gate.allows(NotificationCategory::Completion, false));
    }

    #[test]
    fn gate_defaults_follow_the_config_defaults() {
        let gate = NotificationGate::from_config(&AppConfig::default());
        assert!(gate.allows(NotificationCategory::Alert, true));
        assert!(gate.allows(NotificationCategory::Completion, false));
    }

    #[test]
    fn byte_sizes_format_with_binary_units() {
        assert_eq!(format_byte_size(512.0), "512 B");
        assert_eq!(format_byte_size(2048.0), "2 KB");
        assert_eq!(format_byte_size(5.0 * 1024.0 * 1024.0), "5 MB");
        assert_eq!(format_byte_size(1.5 * 1024.0 * 1024.0 * 1024.0), "1.5 GB");
    }
}
