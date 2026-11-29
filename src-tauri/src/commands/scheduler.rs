use crate::error::{AppError, Result};
use crate::scheduler::{self, ScheduledJob};
use tauri::AppHandle;

// === Scheduled tasks ===

#[tauri::command]
pub async fn list_scheduled_jobs() -> Result<Vec<ScheduledJob>> {
    tokio::task::spawn_blocking(scheduler::list_jobs)
        .await
        .map_err(|e| AppError::process(format!("List scheduled jobs task panicked: {e}")))
}

#[tauri::command]
pub async fn save_scheduled_job(
    app_handle: AppHandle,
    job: ScheduledJob,
) -> Result<Vec<ScheduledJob>> {
    tokio::task::spawn_blocking(move || scheduler::save_job(&app_handle, job))
        .await
        .map_err(|e| AppError::process(format!("Save scheduled job task panicked: {e}")))?
}

#[tauri::command]
pub async fn delete_scheduled_job(
    app_handle: AppHandle,
    job_id: String,
) -> Result<Vec<ScheduledJob>> {
    tokio::task::spawn_blocking(move || scheduler::delete_job(&app_handle, &job_id))
        .await
        .map_err(|e| AppError::process(format!("Delete scheduled job task panicked: {e}")))?
}

#[tauri::command]
pub async fn set_scheduled_job_enabled(
    app_handle: AppHandle,
    job_id: String,
    enabled: bool,
) -> Result<Vec<ScheduledJob>> {
    tokio::task::spawn_blocking(move || scheduler::set_enabled(&app_handle, &job_id, enabled))
        .await
        .map_err(|e| AppError::process(format!("Update scheduled job task panicked: {e}")))?
}

#[tauri::command]
pub async fn run_scheduled_job_now(app_handle: AppHandle, job_id: String) -> Result<()> {
    scheduler::run_now(&app_handle, &job_id).await
}
