// Package tasks provides the unified task center used by deploy, repair,
// backup, and download operations.
package tasks

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/download"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/events"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/fsops"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/i18n"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/notify"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
)

const (
	maxPersistedTasks = 100
	taskUpdatedEvent  = "task-updated"
	taskRemovedEvent  = "task-removed"
)

// TaskKind identifies the operation a task represents.
type TaskKind string

const (
	KindDownload TaskKind = "download"
	KindDeploy   TaskKind = "deploy"
	KindBackup   TaskKind = "backup"
	KindRepair   TaskKind = "repair"
)

// TaskStatus is the lifecycle status of a task.
type TaskStatus string

const (
	StatusQueued      TaskStatus = "queued"
	StatusRunning     TaskStatus = "running"
	StatusPaused      TaskStatus = "paused"
	StatusCancelling  TaskStatus = "cancelling"
	StatusCancelled   TaskStatus = "cancelled"
	StatusSucceeded   TaskStatus = "succeeded"
	StatusFailed      TaskStatus = "failed"
	StatusInterrupted TaskStatus = "interrupted"
)

// IsActive reports whether the task is still in progress.
func (s TaskStatus) IsActive() bool {
	return s == StatusQueued || s == StatusRunning || s == StatusPaused || s == StatusCancelling
}

// IsTerminal reports whether the task has finished.
func (s TaskStatus) IsTerminal() bool { return !s.IsActive() }

// TaskError is the frontend task error payload.
type TaskError struct {
	Code uint32 `json:"code"`
	Kind string `json:"kind"`
}

// TaskRecord is one task-center record.
type TaskRecord struct {
	ID          string            `json:"id"`
	Kind        TaskKind          `json:"kind"`
	TitleKey    string            `json:"title_key"`
	TitleArgs   map[string]string `json:"title_args"`
	TargetID    *string           `json:"target_id"`
	Status      TaskStatus        `json:"status"`
	Progress    *uint8            `json:"progress"`
	Step        string            `json:"step"`
	MessageKey  string            `json:"message_key"`
	Message     string            `json:"message"`
	Cancellable bool              `json:"cancellable"`
	Pausable    bool              `json:"pausable"`
	Error       *TaskError        `json:"error"`
	CreatedAt   string            `json:"created_at"`
	UpdatedAt   string            `json:"updated_at"`
	StartedAt   *string           `json:"started_at"`
	FinishedAt  *string           `json:"finished_at"`
}

// TaskSpec describes a new task.
type TaskSpec struct {
	Kind              TaskKind
	TitleKey          string
	TitleArgs         map[string]string
	TargetID          *string
	Cancellable       bool
	Pausable          bool
	DedupeTarget      bool
	ControlRef        *string
	InitialMessageKey string
	InitialMessage    string
}

// NewTaskSpec creates a task spec with the queued defaults.
func NewTaskSpec(kind TaskKind, titleKey string) TaskSpec {
	return TaskSpec{
		Kind:              kind,
		TitleKey:          titleKey,
		TitleArgs:         map[string]string{},
		InitialMessageKey: "tasks.status.queued",
		InitialMessage:    "排队中",
	}
}

// TaskContext exposes task cancellation and progress to running work.
type TaskContext struct {
	ID  string
	ctx context.Context
}

// IsCancelled reports whether cancellation was requested.
func (c TaskContext) IsCancelled() bool { return c.ctx.Err() != nil }

// Context returns the task's cancellation context.
func (c TaskContext) Context() context.Context { return c.ctx }

// CheckCancelled returns an error when cancellation was requested.
func (c TaskContext) CheckCancelled() error {
	if c.IsCancelled() {
		return apperr.Other(i18n.Current().TaskCancelled())
	}
	return nil
}

// Progress updates the task record while running.
func (c TaskContext) Progress(progress *uint8, step, messageKey, message string) error {
	return updateProgress(c.ID, progress, step, messageKey, message, StatusRunning, true)
}

type taskRuntime struct {
	ctx             context.Context
	cancel          context.CancelFunc
	controlRef      *string
	lastPersistedAt time.Time
}

type taskManager struct {
	mu        sync.Mutex
	records   []TaskRecord
	runtimes  map[string]*taskRuntime
	dataDirFn func() (string, error)
}

func newTaskManager(dataDirFn func() (string, error)) *taskManager {
	return &taskManager{
		records:   []TaskRecord{},
		runtimes:  map[string]*taskRuntime{},
		dataDirFn: dataDirFn,
	}
}

var (
	globalOnce sync.Once
	global     *taskManager
)

func manager() *taskManager {
	globalOnce.Do(func() {
		if global == nil {
			global = newTaskManager(paths.DataDir)
			global.load()
		}
	})
	return global
}

// Initialize loads persisted tasks once at startup and marks interrupted
// active records.
func Initialize() {
	manager()
}

func nowRFC3339() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.999999999-07:00")
}

func newTaskID() (string, error) {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	bytes[6] = (bytes[6] & 0x0f) | 0x40
	bytes[8] = (bytes[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(bytes)
	return encoded[0:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:32], nil
}

func cloneRecord(record TaskRecord) TaskRecord {
	cloned := record
	cloned.TitleArgs = make(map[string]string, len(record.TitleArgs))
	for key, value := range record.TitleArgs {
		cloned.TitleArgs[key] = value
	}
	if record.TargetID != nil {
		value := *record.TargetID
		cloned.TargetID = &value
	}
	if record.Progress != nil {
		value := *record.Progress
		cloned.Progress = &value
	}
	if record.Error != nil {
		value := *record.Error
		cloned.Error = &value
	}
	if record.StartedAt != nil {
		value := *record.StartedAt
		cloned.StartedAt = &value
	}
	if record.FinishedAt != nil {
		value := *record.FinishedAt
		cloned.FinishedAt = &value
	}
	return cloned
}

func cloneRecords(records []TaskRecord) []TaskRecord {
	result := make([]TaskRecord, len(records))
	for index, record := range records {
		result[index] = cloneRecord(record)
	}
	return result
}

func (m *taskManager) tasksFile() (string, error) {
	dir, err := m.dataDirFn()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "tasks.json"), nil
}

func (m *taskManager) load() {
	path, err := m.tasksFile()
	if err != nil {
		return
	}
	content, err := os.ReadFile(path)
	if err == nil {
		var records []TaskRecord
		if err := json.Unmarshal(content, &records); err != nil {
			slog.Warn("Failed to parse persisted task records: " + err.Error())
		} else {
			m.records = records
		}
	}
	now := nowRFC3339()
	changed := false
	for index := range m.records {
		if m.records[index].Status.IsActive() {
			m.records[index].Status = StatusInterrupted
			m.records[index].FinishedAt = &now
			m.records[index].UpdatedAt = now
			m.records[index].MessageKey = "tasks.status.interrupted"
			m.records[index].Message = "应用退出时任务被中断"
			changed = true
		}
	}
	if changed || len(m.records) > 0 {
		m.persistLocked()
	}
}

func (m *taskManager) persistLocked() {
	dir, err := m.dataDirFn()
	if err != nil {
		slog.Warn("Failed to resolve data directory for task persistence: " + err.Error())
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		slog.Warn("Failed to create data directory: " + err.Error())
		return
	}
	active := make([]TaskRecord, 0)
	terminal := make([]TaskRecord, 0)
	for _, record := range m.records {
		if record.Status.IsActive() {
			active = append(active, record)
		} else {
			terminal = append(terminal, record)
		}
	}
	sort.SliceStable(terminal, func(i, j int) bool {
		return terminal[i].UpdatedAt > terminal[j].UpdatedAt
	})
	if len(terminal) > maxPersistedTasks {
		terminal = terminal[:maxPersistedTasks]
	}
	sort.SliceStable(terminal, func(i, j int) bool {
		return terminal[i].CreatedAt < terminal[j].CreatedAt
	})
	active = append(active, terminal...)
	payload, err := json.MarshalIndent(active, "", "  ")
	if err != nil {
		slog.Warn("Failed to serialize task records: " + err.Error())
		return
	}
	path := filepath.Join(dir, "tasks.json")
	tempPath, err := fsops.UniqueSiblingPath(path, "tmp")
	if err != nil {
		slog.Warn("Failed to prepare temp task file: " + err.Error())
		return
	}
	if err := os.WriteFile(tempPath, payload, 0o666); err != nil {
		_ = os.Remove(tempPath)
		slog.Warn("Failed to write task records: " + err.Error())
		return
	}
	if err := fsops.ReplaceFileAtomically(tempPath, path); err != nil {
		_ = os.Remove(tempPath)
		slog.Warn("Failed to persist task records: " + err.Error())
	}
}

func (m *taskManager) hasActiveTaskForTarget(kind TaskKind, targetID string) bool {
	for _, record := range m.records {
		if record.Kind == kind && record.TargetID != nil && *record.TargetID == targetID && record.Status.IsActive() {
			return true
		}
	}
	return false
}

func (m *taskManager) register(parent context.Context, spec TaskSpec) (TaskContext, TaskRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if spec.DedupeTarget && spec.TargetID != nil && m.hasActiveTaskForTarget(spec.Kind, *spec.TargetID) {
		return TaskContext{}, TaskRecord{}, apperr.Other(i18n.Current().TaskAlreadyActive())
	}
	if parent == nil {
		parent = context.Background()
	}
	id, err := newTaskID()
	if err != nil {
		return TaskContext{}, TaskRecord{}, apperr.Io(err.Error())
	}
	now := nowRFC3339()
	taskCtx, cancel := context.WithCancel(parent)
	titleArgs := make(map[string]string, len(spec.TitleArgs))
	for key, value := range spec.TitleArgs {
		titleArgs[key] = value
	}
	record := TaskRecord{
		ID:          id,
		Kind:        spec.Kind,
		TitleKey:    spec.TitleKey,
		TitleArgs:   titleArgs,
		TargetID:    spec.TargetID,
		Status:      StatusQueued,
		Step:        "queued",
		MessageKey:  spec.InitialMessageKey,
		Message:     spec.InitialMessage,
		Cancellable: spec.Cancellable,
		Pausable:    spec.Pausable,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	runtime := &taskRuntime{
		ctx:             taskCtx,
		cancel:          cancel,
		controlRef:      spec.ControlRef,
		lastPersistedAt: time.Now(),
	}
	m.runtimes[id] = runtime
	m.records = append(m.records, record)
	m.persistLocked()
	contextValue := TaskContext{ID: id, ctx: taskCtx}
	recordCopy := cloneRecord(record)
	return contextValue, recordCopy, nil
}

func outcomeError(err error) *TaskError {
	if err == nil {
		return nil
	}
	var appErr *apperr.Error
	if errors.As(err, &appErr) {
		return &TaskError{Code: uint32(appErr.Code()), Kind: appErr.Code().Kind()}
	}
	return &TaskError{Code: uint32(apperr.CodeOther), Kind: apperr.CodeOther.Kind()}
}

func outcomeStatus(err error, tokenCancelled bool) TaskStatus {
	if err == nil {
		return StatusSucceeded
	}
	var appErr *apperr.Error
	if errors.As(err, &appErr) && appErr.Code() == apperr.CodeDownloadCancelled {
		return StatusCancelled
	}
	if tokenCancelled {
		return StatusCancelled
	}
	return StatusFailed
}

func (m *taskManager) finish(id string, err error) {
	m.mu.Lock()
	index := -1
	for i := range m.records {
		if m.records[i].ID == id {
			index = i
			break
		}
	}
	if index < 0 {
		m.mu.Unlock()
		return
	}
	runtime := m.runtimes[id]
	delete(m.runtimes, id)
	tokenCancelled := runtime != nil && runtime.ctx.Err() != nil
	status := outcomeStatus(err, tokenCancelled)
	now := nowRFC3339()
	record := &m.records[index]
	transitioned := !record.Status.IsTerminal()
	if transitioned {
		record.Status = status
		record.FinishedAt = &now
		if record.StartedAt == nil {
			record.StartedAt = &now
		}
		if status == StatusSucceeded {
			progress := uint8(100)
			record.Progress = &progress
		}
		switch {
		case status == StatusCancelled:
			record.MessageKey = "tasks.status.cancelled"
			record.Message = "任务已取消"
		case err != nil:
			record.Error = outcomeError(err)
			record.MessageKey = "tasks.status.failed"
			record.Message = "任务失败"
		default:
			record.MessageKey = "tasks.status.succeeded"
			record.Message = "任务已完成"
		}
		record.UpdatedAt = now
	}
	recordCopy := cloneRecord(*record)
	m.persistLocked()
	m.mu.Unlock()
	if runtime != nil {
		events.Emit(taskUpdatedEvent, recordCopy)
		if transitioned && (status == StatusSucceeded || status == StatusFailed) {
			details := make([]string, 0, len(recordCopy.TitleArgs))
			for _, value := range recordCopy.TitleArgs {
				details = append(details, value)
			}
			notify.NotifyTaskFinished(string(recordCopy.Kind), status == StatusSucceeded, strings.Join(details, " · "))
		}
	}
}

func execute(parent context.Context, spec TaskSpec, work func(TaskContext) error) error {
	taskManagerInstance := manager()
	contextValue, record, err := taskManagerInstance.register(parent, spec)
	if err != nil {
		return err
	}
	events.Emit(taskUpdatedEvent, record)
	outcome := runTaskWork(contextValue, work)
	taskManagerInstance.finish(contextValue.ID, outcome)
	return outcome
}

func runTaskWork(contextValue TaskContext, work func(TaskContext) error) (outcome error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			detail := fmt.Sprint(recovered)
			slog.Error("Task " + contextValue.ID + " work panicked: " + detail)
			outcome = apperr.Process("Task work panicked: " + detail)
		}
	}()
	if work == nil {
		return nil
	}
	return work(contextValue)
}

// Execute runs an async operation while exposing it in the task center.
func Execute(parent context.Context, spec TaskSpec, work func(TaskContext) error) error {
	return execute(parent, spec, work)
}

// ExecuteBlocking runs blocking work while exposing it in the task center.
func ExecuteBlocking(parent context.Context, spec TaskSpec, work func(TaskContext) error) error {
	return execute(parent, spec, work)
}

// ListTasks returns all task records.
func ListTasks() []TaskRecord {
	m := manager()
	m.mu.Lock()
	defer m.mu.Unlock()
	return cloneRecords(m.records)
}

func updateStatus(id string, status TaskStatus, step, messageKey, message string) error {
	m := manager()
	m.mu.Lock()
	index := -1
	for i := range m.records {
		if m.records[i].ID == id {
			index = i
			break
		}
	}
	if index < 0 {
		m.mu.Unlock()
		return apperr.Other(i18n.Current().TaskNotFound())
	}
	record := &m.records[index]
	if !record.Status.IsActive() {
		m.mu.Unlock()
		return nil
	}
	record.Status = status
	record.Step = step
	record.MessageKey = messageKey
	record.Message = message
	record.UpdatedAt = nowRFC3339()
	recordCopy := cloneRecord(*record)
	m.persistLocked()
	m.mu.Unlock()
	events.Emit(taskUpdatedEvent, recordCopy)
	return nil
}

// RequestCancel cancels a cancellable running task.
func RequestCancel(id string) error {
	m := manager()
	m.mu.Lock()
	runtime := m.runtimes[id]
	if runtime == nil {
		m.mu.Unlock()
		return apperr.Other(i18n.Current().TaskNotRunning())
	}
	index := -1
	for i := range m.records {
		if m.records[i].ID == id {
			index = i
			break
		}
	}
	if index < 0 {
		m.mu.Unlock()
		return apperr.Other(i18n.Current().TaskNotFound())
	}
	if !m.records[index].Cancellable {
		m.mu.Unlock()
		return apperr.Other(i18n.Current().TaskNotCancellable())
	}
	if runtime.controlRef != nil {
		download.CancelControl(*runtime.controlRef)
	}
	runtime.cancel()
	m.records[index].Status = StatusCancelling
	m.records[index].UpdatedAt = nowRFC3339()
	recordCopy := cloneRecord(m.records[index])
	m.persistLocked()
	m.mu.Unlock()
	events.Emit(taskUpdatedEvent, recordCopy)
	return nil
}

// RequestPause pauses a pausable running task.
func RequestPause(id string) error {
	m := manager()
	m.mu.Lock()
	if m.runtimes[id] == nil {
		m.mu.Unlock()
		return apperr.Other(i18n.Current().TaskNotRunning())
	}
	index := -1
	for i := range m.records {
		if m.records[i].ID == id {
			index = i
			break
		}
	}
	if index < 0 {
		m.mu.Unlock()
		return apperr.Other(i18n.Current().TaskNotFound())
	}
	if !m.records[index].Pausable {
		m.mu.Unlock()
		return apperr.Other(i18n.Current().TaskNotPausable())
	}
	if m.records[index].Status != StatusRunning {
		m.mu.Unlock()
		return apperr.Other(i18n.Current().TaskPauseNotRunning())
	}
	ref := m.runtimes[id].controlRef
	m.mu.Unlock()
	if ref != nil {
		if err := download.PauseControl(*ref); err != nil {
			return err
		}
	}
	return updateStatus(id, StatusPaused, "paused", "tasks.status.paused", "已暂停")
}

// RequestResume resumes a paused task.
func RequestResume(id string) error {
	m := manager()
	m.mu.Lock()
	if m.runtimes[id] == nil {
		m.mu.Unlock()
		return apperr.Other(i18n.Current().TaskNotRunning())
	}
	index := -1
	for i := range m.records {
		if m.records[i].ID == id {
			index = i
			break
		}
	}
	if index < 0 {
		m.mu.Unlock()
		return apperr.Other(i18n.Current().TaskNotFound())
	}
	if m.records[index].Status != StatusPaused {
		m.mu.Unlock()
		return apperr.Other(i18n.Current().TaskResumeNotPaused())
	}
	ref := m.runtimes[id].controlRef
	m.mu.Unlock()
	if ref != nil {
		if err := download.ResumeControl(*ref); err != nil {
			return err
		}
	}
	return updateStatus(id, StatusRunning, "running", "tasks.status.running", "运行中")
}

// RemoveTask deletes a terminal task record.
func RemoveTask(id string) error {
	m := manager()
	m.mu.Lock()
	index := -1
	for i := range m.records {
		if m.records[i].ID == id {
			index = i
			break
		}
	}
	if index < 0 {
		m.mu.Unlock()
		return apperr.Other(i18n.Current().TaskNotFound())
	}
	if m.records[index].Status.IsActive() {
		m.mu.Unlock()
		return apperr.Other(i18n.Current().TaskStillRunning())
	}
	m.records = append(m.records[:index], m.records[index+1:]...)
	m.persistLocked()
	m.mu.Unlock()
	events.Emit(taskRemovedEvent, id)
	return nil
}

// ClearFinishedTasks removes every terminal task record.
func ClearFinishedTasks() {
	m := manager()
	m.mu.Lock()
	removed := make([]string, 0)
	kept := m.records[:0]
	for _, record := range m.records {
		if record.Status.IsTerminal() {
			removed = append(removed, record.ID)
		} else {
			kept = append(kept, record)
		}
	}
	m.records = kept
	m.persistLocked()
	m.mu.Unlock()
	for _, id := range removed {
		events.Emit(taskRemovedEvent, id)
	}
}

func updateProgress(id string, progress *uint8, step, messageKey, message string, fallbackStatus TaskStatus, checkCancellation bool) error {
	m := manager()
	m.mu.Lock()
	runtime := m.runtimes[id]
	if runtime == nil {
		m.mu.Unlock()
		if checkCancellation {
			return apperr.Other(i18n.Current().TaskNotRunning())
		}
		return nil
	}
	index := -1
	for i := range m.records {
		if m.records[i].ID == id {
			index = i
			break
		}
	}
	if index < 0 {
		m.mu.Unlock()
		return apperr.Other(i18n.Current().TaskNotFound())
	}
	if checkCancellation && runtime.ctx.Err() != nil {
		m.mu.Unlock()
		return apperr.Other(i18n.Current().TaskCancelled())
	}
	record := &m.records[index]
	if !record.Status.IsActive() {
		m.mu.Unlock()
		return nil
	}
	if progress != nil {
		value := *progress
		record.Progress = &value
	}
	record.Step = step
	record.MessageKey = messageKey
	record.Message = message
	if record.Status != StatusCancelling && record.Status != fallbackStatus {
		record.Status = fallbackStatus
	}
	if record.StartedAt == nil {
		now := nowRFC3339()
		record.StartedAt = &now
	}
	record.UpdatedAt = nowRFC3339()
	recordCopy := cloneRecord(*record)
	if time.Since(runtime.lastPersistedAt) >= 2*time.Second {
		m.persistLocked()
		runtime.lastPersistedAt = time.Now()
	}
	m.mu.Unlock()
	events.Emit(taskUpdatedEvent, recordCopy)
	return nil
}

// HandleDownloadProgress updates the task record tied to a download.
func HandleDownloadProgress(taskID string, progress *uint8, step, messageKey, message string) error {
	if taskID == "" {
		return nil
	}
	status := StatusRunning
	switch step {
	case "paused":
		status = StatusPaused
	case "cancelled":
		status = StatusCancelling
	}
	return updateProgress(taskID, progress, step, messageKey, message, status, false)
}

// HandleInstanceProgress updates the newest active deploy or repair task for
// an instance target.
func HandleInstanceProgress(targetID, step, messageKey, message string, progress uint8) error {
	m := manager()
	m.mu.Lock()
	taskID := ""
	for i := len(m.records) - 1; i >= 0; i-- {
		record := m.records[i]
		if (record.Kind == KindRepair || record.Kind == KindDeploy) &&
			record.TargetID != nil && *record.TargetID == targetID && record.Status.IsActive() {
			taskID = record.ID
			break
		}
	}
	m.mu.Unlock()
	if taskID == "" {
		return nil
	}
	p := uint8(progress)
	return updateProgress(taskID, &p, step, messageKey, message, StatusRunning, true)
}
