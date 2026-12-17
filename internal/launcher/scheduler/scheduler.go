// Package scheduler persists and runs scheduled instance operations.
package scheduler

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/events"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/fsops"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/i18n"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/notify"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

const (
	jobsFileName       = "scheduled_jobs.json"
	updateEventName    = "scheduled-jobs-updated"
	schedulerTick      = 20 * time.Second
	maxNameChars       = 60
	maxIntervalMinutes = 10_080
	maxErrorChars      = 300
)

// Job is one persisted scheduled operation.
type Job struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	Action          string  `json:"action"`
	InstanceID      string  `json:"instance_id"`
	Mode            string  `json:"mode"`
	RunAt           *string `json:"run_at"`
	IntervalMinutes *uint32 `json:"interval_minutes"`
	Time            *string `json:"time"`
	Weekday         *uint8  `json:"weekday"`
	Enabled         bool    `json:"enabled"`
	NextRunAt       *string `json:"next_run_at"`
	LastRunAt       *string `json:"last_run_at"`
	LastSuccess     *bool   `json:"last_success"`
	LastError       *string `json:"last_error"`
}

// Executor runs a scheduled job action against the live backend.
type Executor interface {
	ExecuteScheduledAction(action, instanceID string) error
}

// Engine owns the job store and background scheduler loop.
type Engine struct {
	mu        sync.Mutex
	jobs      []Job
	dataDirFn func() (string, error)
	executor  Executor
	started   bool
}

// NewEngine creates an engine backed by the launcher data directory.
func NewEngine() *Engine {
	return &Engine{dataDirFn: paths.DataDir}
}

// SetExecutor installs the action runner used by due jobs.
func (e *Engine) SetExecutor(executor Executor) {
	e.mu.Lock()
	e.executor = executor
	e.mu.Unlock()
}

func jobsPath(dataDir string) string { return filepath.Join(dataDir, jobsFileName) }

func loadJobs(dataDir string) []Job {
	content, err := os.ReadFile(jobsPath(dataDir))
	if err != nil {
		return []Job{}
	}
	var jobs []Job
	if err := json.Unmarshal(content, &jobs); err != nil {
		slog.Warn("Failed to parse scheduled jobs: " + err.Error())
		return []Job{}
	}
	if jobs == nil {
		return []Job{}
	}
	return jobs
}

func writeJobs(dataDir string, jobs []Job) bool {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		slog.Warn("Failed to create data directory: " + err.Error())
		return false
	}
	path := jobsPath(dataDir)
	tempPath, err := fsops.UniqueSiblingPath(path, "tmp")
	if err != nil {
		slog.Warn("Failed to reserve scheduled jobs temp file: " + err.Error())
		return false
	}
	content, err := json.MarshalIndent(jobs, "", "  ")
	if err != nil {
		slog.Warn("Failed to serialize scheduled jobs: " + err.Error())
		return false
	}
	if err := os.WriteFile(tempPath, content, 0o666); err != nil {
		slog.Warn("Failed to write scheduled jobs: " + err.Error())
		_ = os.Remove(tempPath)
		return false
	}
	if err := fsops.ReplaceFileAtomically(tempPath, path); err != nil {
		slog.Warn("Failed to persist scheduled jobs: " + err.Error())
		_ = os.Remove(tempPath)
		return false
	}
	return true
}

func cloneJob(job Job) Job {
	clonePtr := func(value *string) *string {
		if value == nil {
			return nil
		}
		copied := *value
		return &copied
	}
	cloneUint32 := func(value *uint32) *uint32 {
		if value == nil {
			return nil
		}
		copied := *value
		return &copied
	}
	cloneUint8 := func(value *uint8) *uint8 {
		if value == nil {
			return nil
		}
		copied := *value
		return &copied
	}
	cloneBool := func(value *bool) *bool {
		if value == nil {
			return nil
		}
		copied := *value
		return &copied
	}
	copyJob := job
	copyJob.RunAt = clonePtr(job.RunAt)
	copyJob.IntervalMinutes = cloneUint32(job.IntervalMinutes)
	copyJob.Time = clonePtr(job.Time)
	copyJob.Weekday = cloneUint8(job.Weekday)
	copyJob.NextRunAt = clonePtr(job.NextRunAt)
	copyJob.LastRunAt = clonePtr(job.LastRunAt)
	copyJob.LastSuccess = cloneBool(job.LastSuccess)
	copyJob.LastError = clonePtr(job.LastError)
	return copyJob
}

func cloneJobs(jobs []Job) []Job {
	result := make([]Job, len(jobs))
	for i, job := range jobs {
		result[i] = cloneJob(job)
	}
	return result
}

func emitJobs(jobs []Job) {
	events.Emit(updateEventName, cloneJobs(jobs))
}

func randomID() string {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	buffer[6] = (buffer[6] & 0x0f) | 0x40
	buffer[8] = (buffer[8] & 0x3f) | 0x80
	return fmt.Sprintf("%s-%s-%s-%s-%s", hex.EncodeToString(buffer[0:4]), hex.EncodeToString(buffer[4:6]), hex.EncodeToString(buffer[6:8]), hex.EncodeToString(buffer[8:10]), hex.EncodeToString(buffer[10:16]))
}

func parseLocalDatetime(value string) (time.Time, bool) {
	trimmed := strings.TrimSpace(value)
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02T15:04:05"} {
		if parsed, err := time.ParseInLocation(layout, trimmed, time.Local); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func parseLocalTime(value string) (time.Time, bool) {
	parsed, err := time.ParseInLocation("15:04", strings.TrimSpace(value), time.Local)
	if err != nil {
		return time.Time{}, false
	}
	return parsed, true
}

func nextDaily(clock time.Time, now time.Time) time.Time {
	year, month, day := now.Date()
	candidate := time.Date(year, month, day, clock.Hour(), clock.Minute(), 0, 0, time.Local)
	if candidate.After(now) {
		return candidate
	}
	return candidate.AddDate(0, 0, 1)
}

func nextWeekly(weekday uint8, clock time.Time, now time.Time) time.Time {
	delta := (int(weekday) - int(now.Weekday()) + 7) % 7
	year, month, day := now.Date()
	candidate := time.Date(year, month, day+delta, clock.Hour(), clock.Minute(), 0, 0, time.Local)
	if candidate.After(now) {
		return candidate
	}
	return candidate.AddDate(0, 0, 7)
}

func nextRun(job Job, now time.Time) (time.Time, bool) {
	switch job.Mode {
	case "once":
		if job.RunAt == nil {
			return time.Time{}, false
		}
		parsed, ok := parseLocalDatetime(*job.RunAt)
		if !ok || !parsed.After(now) {
			return time.Time{}, false
		}
		return parsed, true
	case "interval":
		if job.IntervalMinutes == nil {
			return time.Time{}, false
		}
		minutes := *job.IntervalMinutes
		if minutes < 1 {
			minutes = 1
		}
		if minutes > maxIntervalMinutes {
			minutes = maxIntervalMinutes
		}
		return now.Add(time.Duration(minutes) * time.Minute), true
	case "daily":
		if job.Time == nil {
			return time.Time{}, false
		}
		clock, ok := parseLocalTime(*job.Time)
		if !ok {
			return time.Time{}, false
		}
		return nextDaily(clock, now), true
	case "weekly":
		if job.Time == nil || job.Weekday == nil || *job.Weekday > 6 {
			return time.Time{}, false
		}
		clock, ok := parseLocalTime(*job.Time)
		if !ok {
			return time.Time{}, false
		}
		return nextWeekly(*job.Weekday, clock, now), true
	default:
		return time.Time{}, false
	}
}

func trimmed(value *string) *string {
	if value == nil {
		return nil
	}
	trimmedValue := strings.TrimSpace(*value)
	if trimmedValue == "" {
		return nil
	}
	return &trimmedValue
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

func validAction(action string) bool {
	switch action {
	case "start_instance", "stop_instance", "backup", "hot_backup", "clear_cache":
		return true
	default:
		return false
	}
}

func notifiesDirectly(action string) bool {
	return action == "stop_instance" || action == "clear_cache"
}

func normalize(job Job) (Job, error) {
	if !validAction(job.Action) {
		return Job{}, apperr.Other("Unknown scheduled action: " + job.Action)
	}
	job.Name = truncateRunes(strings.TrimSpace(job.Name), maxNameChars)
	job.Time = trimmed(job.Time)
	job.RunAt = trimmed(job.RunAt)
	manifest, err := config.LoadManifest()
	if err != nil {
		return Job{}, err
	}
	if _, ok := manifest.Instances[job.InstanceID]; !ok {
		return Job{}, apperr.InstanceNotFound(job.InstanceID)
	}
	now := time.Now()
	locale := i18n.Current()
	switch job.Mode {
	case "once":
		if job.RunAt == nil {
			return Job{}, apperr.Other(locale.ScheduleRunAtRequired())
		}
		parsed, ok := parseLocalDatetime(*job.RunAt)
		if !ok {
			return Job{}, apperr.Other(locale.ScheduleTimeInvalid())
		}
		if !parsed.After(now) {
			return Job{}, apperr.Other(locale.ScheduleTimeInPast())
		}
	case "interval":
		if job.IntervalMinutes == nil {
			return Job{}, apperr.Other(locale.ScheduleIntervalRequired())
		}
		if *job.IntervalMinutes < 1 || *job.IntervalMinutes > maxIntervalMinutes {
			return Job{}, apperr.Other(locale.ScheduleIntervalOutOfRange())
		}
	case "daily":
		timeValue := ""
		if job.Time != nil {
			timeValue = *job.Time
		}
		if _, ok := parseLocalTime(timeValue); !ok {
			return Job{}, apperr.Other(locale.ScheduleTimeInvalid())
		}
	case "weekly":
		if job.Weekday == nil || *job.Weekday > 6 {
			return Job{}, apperr.Other(locale.ScheduleWeekdayInvalid())
		}
		timeValue := ""
		if job.Time != nil {
			timeValue = *job.Time
		}
		if _, ok := parseLocalTime(timeValue); !ok {
			return Job{}, apperr.Other(locale.ScheduleTimeInvalid())
		}
	default:
		return Job{}, apperr.Other(locale.ScheduleTimeInvalid())
	}
	if job.Enabled {
		if next, ok := nextRun(job, now); ok {
			formatted := next.Format(time.RFC3339)
			job.NextRunAt = &formatted
		} else {
			job.NextRunAt = nil
		}
	} else {
		job.NextRunAt = nil
	}
	return job, nil
}

func (e *Engine) dataDir() (string, error) { return e.dataDirFn() }

func (e *Engine) commitJobsLocked(jobs []Job) ([]Job, error) {
	dataDir, err := e.dataDir()
	if err != nil {
		return nil, err
	}
	if !writeJobs(dataDir, jobs) {
		return nil, apperr.Config("")
	}
	e.jobs = jobs
	return cloneJobs(jobs), nil
}

func (e *Engine) ensureLoadedLocked() {
	if e.jobs != nil {
		return
	}
	dataDir, err := e.dataDir()
	if err != nil {
		e.jobs = []Job{}
		return
	}
	e.jobs = loadJobs(dataDir)
}

// Initialize loads persisted jobs and repairs expired or missing next runs.
func (e *Engine) Initialize() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.ensureLoadedLocked()
	now := time.Now()
	changed := false
	jobs := cloneJobs(e.jobs)
	for index := range jobs {
		job := &jobs[index]
		if !job.Enabled {
			continue
		}
		var nextFormatted *string
		if next, ok := nextRun(*job, now); ok {
			value := next.Format(time.RFC3339)
			nextFormatted = &value
		}
		current := ""
		if job.NextRunAt != nil {
			current = *job.NextRunAt
		}
		if nextFormatted == nil || current != *nextFormatted {
			job.NextRunAt = nextFormatted
			changed = true
		}
		if job.NextRunAt == nil {
			job.Enabled = false
			changed = true
		}
	}
	if changed {
		if dataDir, err := e.dataDir(); err == nil {
			_ = writeJobs(dataDir, jobs)
		}
		e.jobs = jobs
	}
}

// List returns all scheduled jobs in store order.
func (e *Engine) List() []Job {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.ensureLoadedLocked()
	return cloneJobs(e.jobs)
}

// Save validates and inserts or updates a job.
func (e *Engine) Save(job Job) ([]Job, error) {
	normalized, err := normalize(job)
	if err != nil {
		return nil, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.ensureLoadedLocked()
	nextJobs := cloneJobs(e.jobs)
	if normalized.ID == "" {
		normalized.ID = randomID()
		normalized.LastRunAt = nil
		normalized.LastSuccess = nil
		normalized.LastError = nil
		nextJobs = append(nextJobs, normalized)
	} else {
		index := -1
		for i, item := range nextJobs {
			if item.ID == normalized.ID {
				index = i
				break
			}
		}
		if index < 0 {
			return nil, apperr.Other(i18n.Current().ScheduleJobNotFound())
		}
		normalized.LastRunAt = nextJobs[index].LastRunAt
		normalized.LastSuccess = nextJobs[index].LastSuccess
		normalized.LastError = nextJobs[index].LastError
		nextJobs[index] = normalized
	}
	result, err := e.commitJobsLocked(nextJobs)
	if err != nil {
		return nil, err
	}
	emitJobs(result)
	return result, nil
}

// Delete removes a job by id.
func (e *Engine) Delete(id string) ([]Job, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.ensureLoadedLocked()
	nextJobs := cloneJobs(e.jobs)
	index := -1
	for i, job := range nextJobs {
		if job.ID == id {
			index = i
			break
		}
	}
	if index < 0 {
		return nil, apperr.Other(i18n.Current().ScheduleJobNotFound())
	}
	nextJobs = append(nextJobs[:index], nextJobs[index+1:]...)
	result, err := e.commitJobsLocked(nextJobs)
	if err != nil {
		return nil, err
	}
	emitJobs(result)
	return result, nil
}

// SetEnabled toggles a job and recomputes its next run time.
func (e *Engine) SetEnabled(id string, enabled bool) ([]Job, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.ensureLoadedLocked()
	nextJobs := cloneJobs(e.jobs)
	index := -1
	for i, job := range nextJobs {
		if job.ID == id {
			index = i
			break
		}
	}
	if index < 0 {
		return nil, apperr.Other(i18n.Current().ScheduleJobNotFound())
	}
	job := nextJobs[index]
	job.Enabled = enabled
	if enabled {
		next, ok := nextRun(job, time.Now())
		if !ok {
			return nil, apperr.Other(i18n.Current().ScheduleNoNextRun())
		}
		formatted := next.Format(time.RFC3339)
		job.NextRunAt = &formatted
	} else {
		job.NextRunAt = nil
	}
	nextJobs[index] = job
	result, err := e.commitJobsLocked(nextJobs)
	if err != nil {
		return nil, err
	}
	emitJobs(result)
	return result, nil
}

func errorText(err error) string {
	var appErr *apperr.Error
	if errors.As(err, &appErr) {
		if detail := appErr.Detail(); detail != "" {
			return detail
		}
	}
	return err.Error()
}

func (e *Engine) executeJob(job Job) error {
	if !validAction(job.Action) {
		return apperr.Other("Unknown scheduled action: " + job.Action)
	}
	e.mu.Lock()
	executor := e.executor
	e.mu.Unlock()
	if executor == nil {
		return apperr.Other("Scheduler executor is not configured")
	}
	return executor.ExecuteScheduledAction(job.Action, job.InstanceID)
}

func (e *Engine) recordOutcome(id string, outcomeErr error) {
	now := time.Now()
	e.mu.Lock()
	e.ensureLoadedLocked()
	index := -1
	for i, job := range e.jobs {
		if job.ID == id {
			index = i
			break
		}
	}
	if index < 0 {
		e.mu.Unlock()
		return
	}
	job := &e.jobs[index]
	lastRun := now.Format(time.RFC3339)
	job.LastRunAt = &lastRun
	success := outcomeErr == nil
	job.LastSuccess = &success
	if outcomeErr != nil {
		text := truncateRunes(redact.Text(errorText(outcomeErr)), maxErrorChars)
		job.LastError = &text
	} else {
		job.LastError = nil
	}
	if job.Mode == "once" {
		job.Enabled = false
		job.NextRunAt = nil
	} else if job.Enabled {
		if next, ok := nextRun(*job, now); ok {
			formatted := next.Format(time.RFC3339)
			job.NextRunAt = &formatted
		} else {
			job.NextRunAt = nil
		}
	}
	if dataDir, err := e.dataDir(); err == nil {
		_ = writeJobs(dataDir, e.jobs)
	}
	jobName := job.Name
	jobAction := job.Action
	result := cloneJobs(e.jobs)
	e.mu.Unlock()
	emitJobs(result)
	// Backup and instance-start runs already surface their outcome through
	// the task center; notifying here as well would report them twice.
	if notifiesDirectly(jobAction) {
		notify.NotifyScheduledJob(jobName, jobAction, success)
	}
}

// RunNow executes a job immediately and records its outcome.
func (e *Engine) RunNow(id string) error {
	e.mu.Lock()
	e.ensureLoadedLocked()
	var found *Job
	for _, job := range e.jobs {
		if job.ID == id {
			copyJob := cloneJob(job)
			found = &copyJob
			break
		}
	}
	e.mu.Unlock()
	if found == nil {
		return apperr.Other(i18n.Current().ScheduleJobNotFound())
	}
	outcome := e.executeJob(*found)
	e.recordOutcome(id, outcome)
	return outcome
}

func isDue(job Job, now time.Time) bool {
	if job.NextRunAt == nil {
		return false
	}
	parsed, err := time.Parse(time.RFC3339, *job.NextRunAt)
	if err != nil {
		return false
	}
	return !parsed.After(now)
}

// RunDueJobs executes all enabled jobs whose next run is due, one at a time.
func (e *Engine) RunDueJobs() {
	now := time.Now()
	e.mu.Lock()
	e.ensureLoadedLocked()
	due := make([]Job, 0)
	for _, job := range e.jobs {
		if job.Enabled && isDue(job, now) {
			due = append(due, cloneJob(job))
		}
	}
	e.mu.Unlock()
	for _, job := range due {
		outcome := e.executeJob(job)
		e.recordOutcome(job.ID, outcome)
	}
}

// Start launches the background scheduler loop once.
func (e *Engine) Start() {
	e.mu.Lock()
	if e.started {
		e.mu.Unlock()
		return
	}
	e.started = true
	e.mu.Unlock()
	go func() {
		for {
			e.RunDueJobs()
			time.Sleep(schedulerTick)
		}
	}()
}
