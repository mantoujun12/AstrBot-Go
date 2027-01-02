//! Process management utilities.

mod control;
mod manager;
mod monitor;
mod resource;

#[cfg(any(target_os = "macos", target_os = "linux"))]
pub(crate) mod libc_api;

#[cfg(target_os = "windows")]
pub(crate) mod win_api;

use std::path::PathBuf;
use std::time::Duration;

use serde::{Deserialize, Serialize};

pub use control::{
    can_signal_expected_process, check_port_available, find_available_port, force_kill,
    graceful_shutdown, is_expected_process_alive, resolve_process_executable_path,
};
pub use manager::InstanceGuard;
pub use manager::ProcessManager;
pub(crate) use resource::{
    compute_disk_usage, sample_metric, sample_process_resources, unix_secs_now, AlertTracker,
    CpuMeter, ResourceHistory,
};
pub use resource::{ResourceAlertThreshold, ResourceSample};
#[cfg(target_os = "windows")]
pub(crate) use win_api::JobObject;

/// Timeout (in seconds) for waiting for the startup log message.
pub const STARTUP_TIMEOUT_SECS: u64 = 300;

/// Timeout (in seconds) for Windows liveness probes. After this many seconds
/// of consecutive probe failures via `ALIVE_EXIT_THRESHOLD`, the process is
/// treated as dead.
#[cfg(target_os = "windows")]
pub const LIVENESS_TIMEOUT_SECS: u64 = 300;

/// Liveness probe interval in seconds.
const LIVENESS_PROBE_INTERVAL_SECS: u64 = 5;

/// Runtime monitor tick interval (also the fixed liveness probe interval).
const MONITOR_INTERVAL: Duration = Duration::from_secs(LIVENESS_PROBE_INTERVAL_SECS);

/// Base backoff delay for the first auto-restart attempt.
pub const AUTO_RESTART_BASE_DELAY_SECS: u64 = 5;

/// Upper bound for auto-restart backoff delays.
pub const AUTO_RESTART_MAX_DELAY_SECS: u64 = 300;

/// Continuous runtime after which consecutive crash attempts are reset,
/// treating the instance as stably running.
pub const AUTO_RESTART_STABLE_RUN_SECS: u64 = 300;

/// Backoff delay (in seconds) for the given 1-based restart attempt.
///
/// Exponential: 5s, 10s, 20s, 40s, 80s, 160s, capped at 300s.
pub fn auto_restart_delay_secs(attempt: u32) -> u64 {
    let shift = attempt.saturating_sub(1).min(10);
    AUTO_RESTART_BASE_DELAY_SECS
        .saturating_mul(1u64 << shift)
        .min(AUTO_RESTART_MAX_DELAY_SECS)
}

/// Timeout for graceful shutdown before force killing.
const GRACEFUL_SHUTDOWN_TIMEOUT: Duration = Duration::from_secs(60);

/// On Windows, number of consecutive liveness probe failures before treating
/// process-alive as definitively false.
///
/// Computed as `ceil(LIVENESS_TIMEOUT_SECS / LIVENESS_PROBE_INTERVAL_SECS)` so
/// the total tolerance window is at least [`LIVENESS_TIMEOUT_SECS`].
#[cfg(target_os = "windows")]
const ALIVE_EXIT_THRESHOLD: u32 =
    LIVENESS_TIMEOUT_SECS.div_ceil(LIVENESS_PROBE_INTERVAL_SECS) as u32;

#[derive(Debug, Clone, Copy, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "snake_case")]
pub enum InstanceState {
    Stopped,
    Starting,
    Running,
    Stopping,
}

#[derive(Debug, Clone, Serialize)]
pub struct RuntimeEvent {
    pub instance_id: String,
    pub state: InstanceState,
}

/// Event payload for resource alert notifications.
#[derive(Debug, Clone, Serialize)]
pub struct ResourceAlertEvent {
    pub instance_id: String,
    pub metric: String,
    pub value: f64,
    pub threshold: f64,
}

/// Payload emitted to the frontend when an instance exits unexpectedly and
/// the auto-restart machinery reacts to it.
#[derive(Debug, Clone, Serialize)]
pub struct InstanceRestartEvent {
    pub instance_id: String,
    pub instance_name: String,
    /// Consecutive crash count that triggered this reaction (1-based).
    pub attempt: u32,
    pub max_retries: u32,
    /// Whether another restart is still scheduled.
    pub will_retry: bool,
    /// Delay before the next restart attempt, in seconds.
    pub delay_secs: u64,
    /// Diagnostic reason for the exit.
    pub reason: String,
    /// Bounded, pre-redacted tail of the instance's recent output, oldest
    /// first, so the UI can show what happened last without another roundtrip.
    pub recent_logs: Vec<String>,
}

/// Prefix of the exit reason recorded when a scheduled auto-restart fails to
/// launch. Such reasons embed the launch error, which can carry user paths,
/// so OS notifications must not show them.
pub(crate) const LAUNCH_FAILURE_REASON_PREFIX: &str = "launch failed:";

/// Information about a running instance.
#[derive(Debug, Clone)]
pub struct InstanceProcess {
    pub pid: u32,
    pub executable_path: PathBuf,
    pub port: u16,
    pub dashboard_enabled: bool,
    /// Keeps the Windows job handle alive while the instance is tracked. When
    /// the slot is removed, dropping this handle lets KILL_ON_JOB_CLOSE clean up
    /// any remaining processes in the job.
    #[cfg(target_os = "windows")]
    pub(crate) job_object: JobObject,
    #[cfg(target_os = "windows")]
    pub(crate) launch_exited: std::sync::Arc<std::sync::atomic::AtomicBool>,
    /// Number of consecutive failed liveness probes.
    /// Always 0 on non-Windows (no retry mechanism).
    pub(crate) alive_failure_count: u32,
    /// When to perform the next liveness probe (fixed interval).
    /// Always `None` on non-Windows (no retry mechanism).
    pub(crate) next_alive_check_at: Option<std::time::Instant>,
    /// Historical resource usage samples (ring buffer).
    pub(crate) resource_history: ResourceHistory,
    /// Configured alert thresholds for this instance.
    pub(crate) resource_thresholds: ResourceAlertThreshold,
    /// Tracks breached metrics across samples so alerts fire and clear on
    /// confirmed transitions instead of every monitor tick.
    pub(crate) alert_tracker: AlertTracker,
    /// When the process transitioned into `Live`. Used to reset the
    /// auto-restart budget after a stable runtime.
    pub(crate) started_at: Option<std::time::Instant>,
}

/// Typed runtime info returned by the process manager.
///
/// Each variant carries only data the ProcessManager uniquely owns.
/// Config-derived fields (configured port, dashboard_enabled when stopped)
/// are read from their sources of truth at snapshot assembly time.
#[derive(Debug, Clone)]
pub enum InstanceRuntimeInfo {
    /// Launch in progress — config-derived fields are read from their
    /// sources of truth at snapshot assembly time.
    Starting,
    /// Process running.
    Live {
        port: u16,
        dashboard_enabled: bool,
        started_at_ms: Option<i64>,
    },
    /// Shutdown in progress. Values captured from Live at transition time.
    Stopping {
        port: u16,
        dashboard_enabled: bool,
        started_at_ms: Option<i64>,
    },
}

impl InstanceProcess {
    pub(crate) fn new(
        pid: u32,
        executable_path: PathBuf,
        port: u16,
        dashboard_enabled: bool,
        #[cfg(target_os = "windows")] job_object: JobObject,
        #[cfg(target_os = "windows")] launch_exited: std::sync::Arc<std::sync::atomic::AtomicBool>,
    ) -> Self {
        Self {
            pid,
            executable_path,
            port,
            dashboard_enabled,
            #[cfg(target_os = "windows")]
            job_object,
            #[cfg(target_os = "windows")]
            launch_exited,
            alive_failure_count: 0,
            next_alive_check_at: None,
            resource_history: ResourceHistory::new(),
            resource_thresholds: ResourceAlertThreshold::default(),
            alert_tracker: AlertTracker::default(),
            started_at: Some(std::time::Instant::now()),
        }
    }

    /// Converts the monotonic start instant into a wall-clock Unix epoch timestamp.
    pub(crate) fn started_at_epoch_ms(&self) -> Option<i64> {
        self.started_at.map(|started| {
            let elapsed_ms = i64::try_from(started.elapsed().as_millis()).unwrap_or(i64::MAX);
            chrono::Utc::now()
                .timestamp_millis()
                .saturating_sub(elapsed_ms)
        })
    }
}

#[cfg(test)]
mod tests {
    use std::collections::HashMap;

    use super::manager::{ProcessState, RestartTracker};
    use super::{
        auto_restart_delay_secs, AUTO_RESTART_BASE_DELAY_SECS, AUTO_RESTART_MAX_DELAY_SECS,
    };

    #[test]
    fn backoff_is_exponential_and_capped() {
        assert_eq!(auto_restart_delay_secs(0), AUTO_RESTART_BASE_DELAY_SECS);
        assert_eq!(auto_restart_delay_secs(1), 5);
        assert_eq!(auto_restart_delay_secs(2), 10);
        assert_eq!(auto_restart_delay_secs(3), 20);
        assert_eq!(auto_restart_delay_secs(4), 40);
        assert_eq!(auto_restart_delay_secs(5), 80);
        assert_eq!(auto_restart_delay_secs(6), 160);
        assert_eq!(auto_restart_delay_secs(7), AUTO_RESTART_MAX_DELAY_SECS);
        assert_eq!(auto_restart_delay_secs(99), AUTO_RESTART_MAX_DELAY_SECS);
    }

    #[test]
    fn scheduled_restart_aborts_when_tracker_is_cancelled_or_missing() {
        let mut state = ProcessState {
            slots: HashMap::new(),
            shutting_down: false,
            restarts: HashMap::new(),
        };
        state.restarts.insert(
            "bot".to_string(),
            RestartTracker {
                cancelled: false,
                ..Default::default()
            },
        );
        assert!(!state.should_abort_scheduled_restart("bot"));
        if let Some(tracker) = state.restarts.get_mut("bot") {
            tracker.cancelled = true;
        }
        assert!(state.should_abort_scheduled_restart("bot"));
        state.restarts.remove("bot");
        assert!(state.should_abort_scheduled_restart("bot"));
    }
}
