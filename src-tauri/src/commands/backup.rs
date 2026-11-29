use super::instance_task_spec;
use super::AppState;
use crate::backup;
use crate::error::{AppError, Result};
use crate::i18n::current_locale;
use crate::process::{InstanceRuntimeInfo, ProcessManager};
use crate::tasks::{self, TaskKind};
use std::future::Future;
use tauri::{AppHandle, State};

// === Backup ===

#[tauri::command]
pub async fn create_backup(
    app_handle: AppHandle,
    instance_id: String,
    note: Option<String>,
    state: State<'_, AppState>,
) -> Result<String> {
    let guard = state.process_manager.acquire_guard(&instance_id)?;
    let spec = instance_task_spec(TaskKind::Backup, "tasks.titles.createBackup", &instance_id);
    tasks::execute_blocking(app_handle, spec, move |context| {
        context.progress(
            Some(0),
            "backup",
            "progress.deploy.backingUpData",
            "正在备份数据…",
        )?;
        let result = backup::create_backup(&instance_id, false, note.as_deref());
        if result.is_ok() {
            context.progress(
                Some(100),
                "done",
                "progress.deploy.dataBackupDone",
                "数据备份完成",
            )?;
        }
        drop(guard);
        result
    })
    .await
}

#[tauri::command]
pub async fn create_hot_backup(
    app_handle: AppHandle,
    instance_id: String,
    note: Option<String>,
    state: State<'_, AppState>,
) -> Result<String> {
    hot_backup_instance(&app_handle, &state.process_manager, &instance_id, note).await
}

/// Stop a running instance, back it up, and start it again.
///
/// A stopped instance is backed up directly and left stopped. A running
/// instance is restarted even when the backup fails, so it is never left
/// silently stopped; when that restart fails too, both errors are reported.
/// The whole flow is a single task-center task, so progress and the
/// completion notification behave exactly like a plain backup.
pub(crate) async fn hot_backup_instance(
    app_handle: &AppHandle,
    process_manager: &ProcessManager,
    instance_id: &str,
    note: Option<String>,
) -> Result<String> {
    let was_running = match process_manager.get_runtime_info().get(instance_id) {
        Some(InstanceRuntimeInfo::Live { .. }) => true,
        Some(InstanceRuntimeInfo::Starting | InstanceRuntimeInfo::Stopping { .. }) => {
            return Err(AppError::process(format!(
                "Instance {instance_id}: another operation is in progress"
            )));
        }
        None => false,
    };

    let spec = instance_task_spec(TaskKind::Backup, "tasks.titles.hotBackup", instance_id);
    let pm = process_manager.clone();
    let id = instance_id.to_string();
    tasks::execute(app_handle.clone(), spec, move |context| async move {
        let stop = || async {
            context.progress(
                Some(10),
                "stop",
                "progress.deploy.stoppingInstance",
                "正在停止实例…",
            )?;
            pm.stop_instance(&id).await
        };
        let backup = || async {
            context.progress(
                Some(40),
                "backup",
                "progress.deploy.backingUpData",
                "正在备份数据…",
            )?;
            let guard = pm.acquire_guard(&id)?;
            let backup_id = id.clone();
            let note = note.clone();
            let result = tokio::task::spawn_blocking(move || {
                backup::create_backup(&backup_id, false, note.as_deref())
            })
            .await
            .map_err(|e| AppError::process(format!("Backup task panicked: {e}")))?;
            // The guard must be gone before the restart below re-enters the
            // lifecycle slot, including on the failure path.
            drop(guard);
            result
        };
        let start = || async {
            context.progress(
                Some(80),
                "start",
                "progress.deploy.startingInstance",
                "正在启动实例…",
            )?;
            pm.start_instance(&id, context.app_handle.clone())
                .await
                .map(|_| ())
        };
        orchestrate_hot_backup(was_running, stop, backup, start).await
    })
    .await
}

/// Run the hot-backup sequence against the injected lifecycle steps.
///
/// When the instance was running, a failed backup still triggers the restart
/// to restore the original state; the backup error stays the primary failure
/// and a failing restart is appended to it.
async fn orchestrate_hot_backup<Stop, StopFut, Backup, BackupFut, Start, StartFut>(
    was_running: bool,
    stop: Stop,
    backup: Backup,
    start: Start,
) -> Result<String>
where
    Stop: FnOnce() -> StopFut,
    StopFut: Future<Output = Result<()>>,
    Backup: FnOnce() -> BackupFut,
    BackupFut: Future<Output = Result<String>>,
    Start: FnOnce() -> StartFut,
    StartFut: Future<Output = Result<()>>,
{
    if !was_running {
        return backup().await;
    }
    stop().await?;
    let backup_result = backup().await;
    let start_result = start().await;
    match (backup_result, start_result) {
        (Ok(path), Ok(())) => Ok(path),
        (Err(backup_error), Ok(())) => Err(backup_error),
        (Ok(_), Err(start_error)) => Err(AppError::process(
            current_locale().hot_backup_restart_failed(&error_text(&start_error)),
        )),
        (Err(backup_error), Err(start_error)) => Err(AppError::backup(
            current_locale().hot_backup_failed_and_restart_failed(
                &error_text(&backup_error),
                &error_text(&start_error),
            ),
        )),
    }
}

/// User-facing detail of an error, falling back to the debug-style display
/// when the error carries no detail payload.
fn error_text(error: &AppError) -> String {
    if error.detail().is_empty() {
        error.to_string()
    } else {
        error.detail().to_string()
    }
}

#[tauri::command]
pub async fn restore_backup(
    app_handle: AppHandle,
    backup_path: String,
    state: State<'_, AppState>,
) -> Result<()> {
    let (resolved_path, metadata) = backup::resolve_restore_backup_input(&backup_path)?;
    let instance_id = metadata.instance_id.clone();
    let guard = state.process_manager.acquire_guard(&instance_id)?;
    let spec = instance_task_spec(TaskKind::Backup, "tasks.titles.restoreBackup", &instance_id);
    tasks::execute_blocking(app_handle, spec, move |context| {
        context.progress(
            Some(0),
            "restore",
            "progress.deploy.restoringData",
            "正在还原数据…",
        )?;
        let result = backup::restore_backup_with_input(resolved_path, metadata);
        if result.is_ok() {
            context.progress(
                Some(100),
                "done",
                "progress.deploy.dataRestored",
                "数据还原完成",
            )?;
        }
        drop(guard);
        result
    })
    .await
}

#[tauri::command]
pub async fn delete_backup(backup_path: String) -> Result<()> {
    tokio::task::spawn_blocking(move || backup::delete_backup(&backup_path))
        .await
        .map_err(|e| AppError::process(format!("Delete backup task panicked: {}", e)))?
}

#[cfg(test)]
#[allow(clippy::expect_used)]
mod tests {
    use super::*;
    use crate::error::ErrorKind;
    use std::sync::{Arc, Mutex};

    type Calls = Arc<Mutex<Vec<&'static str>>>;
    type BoxFuture<T> = std::pin::Pin<Box<dyn Future<Output = T>>>;

    fn tracked(calls: &Calls, step: &'static str) {
        calls.lock().expect("calls lock").push(step);
    }

    fn call_log(calls: &Calls) -> Vec<&'static str> {
        calls.lock().expect("calls lock").clone()
    }

    fn step(calls: Calls, name: &'static str) -> impl FnOnce() -> BoxFuture<Result<()>> {
        move || {
            Box::pin(async move {
                tracked(&calls, name);
                Ok(())
            })
        }
    }

    fn failing_step(
        calls: Calls,
        name: &'static str,
        error: AppError,
    ) -> impl FnOnce() -> BoxFuture<Result<()>> {
        move || {
            Box::pin(async move {
                tracked(&calls, name);
                Err(error)
            })
        }
    }

    fn backup_step(
        calls: Calls,
        outcome: std::result::Result<&'static str, AppError>,
    ) -> impl FnOnce() -> BoxFuture<Result<String>> {
        move || {
            Box::pin(async move {
                tracked(&calls, "backup");
                outcome.map(str::to_string)
            })
        }
    }

    fn failure(result: Result<String>) -> (ErrorKind, String) {
        let error = result.expect_err("expected an error");
        (error.kind(), error.detail().to_string())
    }

    #[tokio::test]
    async fn stopped_instance_is_backed_up_without_lifecycle_steps() {
        let calls: Calls = Arc::new(Mutex::new(Vec::new()));

        let result = orchestrate_hot_backup(
            false,
            step(Arc::clone(&calls), "stop"),
            backup_step(Arc::clone(&calls), Ok("/backups/a.zip")),
            step(Arc::clone(&calls), "start"),
        )
        .await;

        assert_eq!(result.ok().as_deref(), Some("/backups/a.zip"));
        assert_eq!(call_log(&calls), vec!["backup"]);
    }

    #[tokio::test]
    async fn running_instance_is_stopped_backed_up_and_restarted() {
        let calls: Calls = Arc::new(Mutex::new(Vec::new()));

        let result = orchestrate_hot_backup(
            true,
            step(Arc::clone(&calls), "stop"),
            backup_step(Arc::clone(&calls), Ok("/backups/a.zip")),
            step(Arc::clone(&calls), "start"),
        )
        .await;

        assert_eq!(result.ok().as_deref(), Some("/backups/a.zip"));
        assert_eq!(call_log(&calls), vec!["stop", "backup", "start"]);
    }

    #[tokio::test]
    async fn failed_stop_aborts_before_the_backup() {
        let calls: Calls = Arc::new(Mutex::new(Vec::new()));

        let result = orchestrate_hot_backup(
            true,
            failing_step(Arc::clone(&calls), "stop", AppError::process("stop boom")),
            backup_step(Arc::clone(&calls), Ok("/backups/a.zip")),
            step(Arc::clone(&calls), "start"),
        )
        .await;

        assert_eq!(
            failure(result),
            (ErrorKind::Process, "stop boom".to_string())
        );
        assert_eq!(call_log(&calls), vec!["stop"]);
    }

    #[tokio::test]
    async fn failed_backup_still_restarts_and_reports_the_backup_error() {
        let calls: Calls = Arc::new(Mutex::new(Vec::new()));

        let result = orchestrate_hot_backup(
            true,
            step(Arc::clone(&calls), "stop"),
            backup_step(Arc::clone(&calls), Err(AppError::backup("backup boom"))),
            step(Arc::clone(&calls), "start"),
        )
        .await;

        assert_eq!(
            failure(result),
            (ErrorKind::Backup, "backup boom".to_string())
        );
        assert_eq!(call_log(&calls), vec!["stop", "backup", "start"]);
    }

    #[tokio::test]
    async fn failed_backup_and_failed_restart_report_both_errors() {
        let calls: Calls = Arc::new(Mutex::new(Vec::new()));

        let result = orchestrate_hot_backup(
            true,
            step(Arc::clone(&calls), "stop"),
            backup_step(Arc::clone(&calls), Err(AppError::backup("backup boom"))),
            failing_step(
                Arc::clone(&calls),
                "start",
                AppError::process("restart boom"),
            ),
        )
        .await;

        let (kind, detail) = failure(result);
        assert_eq!(kind, ErrorKind::Backup);
        assert!(detail.contains("backup boom"), "detail: {detail}");
        assert!(detail.contains("restart boom"), "detail: {detail}");
        assert_eq!(call_log(&calls), vec!["stop", "backup", "start"]);
    }

    #[tokio::test]
    async fn failed_restart_after_a_successful_backup_is_reported() {
        let calls: Calls = Arc::new(Mutex::new(Vec::new()));

        let result = orchestrate_hot_backup(
            true,
            step(Arc::clone(&calls), "stop"),
            backup_step(Arc::clone(&calls), Ok("/backups/a.zip")),
            failing_step(
                Arc::clone(&calls),
                "start",
                AppError::process("restart boom"),
            ),
        )
        .await;

        let (kind, detail) = failure(result);
        assert_eq!(kind, ErrorKind::Process);
        assert!(detail.contains("restart boom"), "detail: {detail}");
        assert_eq!(call_log(&calls), vec!["stop", "backup", "start"]);
    }
}
