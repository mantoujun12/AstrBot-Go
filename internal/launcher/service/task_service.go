package service

import (
	"context"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/diagnostics"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/logbus"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/tasks"
)

// TaskService exposes the unified task center to the frontend.
type TaskService struct{}

// ServiceStartup loads persisted task records and marks interrupted tasks.
func (s *TaskService) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	tasks.Initialize()
	return nil
}

// ListTasks returns every task record.
func (s *TaskService) ListTasks() []tasks.TaskRecord {
	return tasks.ListTasks()
}

// CancelTask requests cancellation of a task.
func (s *TaskService) CancelTask(taskID string) error {
	return tasks.RequestCancel(taskID)
}

// PauseTask pauses a running task.
func (s *TaskService) PauseTask(taskID string) error {
	return tasks.RequestPause(taskID)
}

// ResumeTask resumes a paused task.
func (s *TaskService) ResumeTask(taskID string) error {
	return tasks.RequestResume(taskID)
}

// RemoveTask deletes a terminal task record.
func (s *TaskService) RemoveTask(taskID string) error {
	return tasks.RemoveTask(taskID)
}

// ClearFinishedTasks removes every terminal task record.
func (s *TaskService) ClearFinishedTasks() error {
	tasks.ClearFinishedTasks()
	return nil
}

// LogService exposes persisted log history to the frontend.
type LogService struct{}

// GetInstanceLogs returns the most recent persisted log entries for a source.
func (s *LogService) GetInstanceLogs(source string, tailLines *uint32) []logbus.LogEntry {
	tail := uint32(500)
	if tailLines != nil {
		tail = *tailLines
	}
	if tail < 1 {
		tail = 1
	}
	if tail > 2000 {
		tail = 2000
	}
	return logbus.ReadHistory(source, int(tail))
}

// ExportDiagnosticsBundle writes a redacted diagnostics zip at destination.
func (s *LogService) ExportDiagnosticsBundle(destination string) (diagnostics.Summary, error) {
	return diagnostics.Export(strings.TrimSpace(destination))
}
