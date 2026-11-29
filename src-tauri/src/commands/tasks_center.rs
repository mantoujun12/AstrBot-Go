use crate::error::{AppError, Result};
use crate::tasks::{self, TaskRecord};
use tauri::AppHandle;

// === Unified task center ===

#[tauri::command]
pub async fn list_tasks() -> Result<Vec<TaskRecord>> {
    tokio::task::spawn_blocking(tasks::list_tasks)
        .await
        .map_err(|e| AppError::process(format!("List tasks task panicked: {e}")))
}

#[tauri::command]
pub async fn cancel_task(task_id: String) -> Result<()> {
    tokio::task::spawn_blocking(move || tasks::request_cancel(&task_id))
        .await
        .map_err(|e| AppError::process(format!("Cancel task panicked: {e}")))?
}

#[tauri::command]
pub async fn pause_task(task_id: String) -> Result<()> {
    tokio::task::spawn_blocking(move || tasks::request_pause(&task_id))
        .await
        .map_err(|e| AppError::process(format!("Pause task panicked: {e}")))?
}

#[tauri::command]
pub async fn resume_task(task_id: String) -> Result<()> {
    tokio::task::spawn_blocking(move || tasks::request_resume(&task_id))
        .await
        .map_err(|e| AppError::process(format!("Resume task panicked: {e}")))?
}

#[tauri::command]
pub async fn remove_task(app_handle: AppHandle, task_id: String) -> Result<()> {
    tokio::task::spawn_blocking(move || tasks::remove_task(&app_handle, &task_id))
        .await
        .map_err(|e| AppError::process(format!("Remove task panicked: {e}")))?
}

#[tauri::command]
pub async fn clear_finished_tasks(app_handle: AppHandle) -> Result<()> {
    tokio::task::spawn_blocking(move || tasks::clear_finished_tasks(&app_handle))
        .await
        .map_err(|e| AppError::process(format!("Clear finished tasks panicked: {e}")))
}
