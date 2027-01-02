// Package process manages the running AstrBot instance processes and their
// lifecycle state.
package process

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/backup"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/events"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/i18n"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/logbus"
	launcherNotify "github.com/mantoujun12/AstrBot-Go/internal/launcher/notify"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

const (
	monitorInterval      = 5 * time.Second
	autoRestartBaseDelay = 5 * time.Second
	autoRestartMaxDelay  = 300 * time.Second
	autoRestartStableRun = 300 * time.Second
	launchFailurePrefix  = "launch failed: "
)

// InstanceOwnership is an opaque platform resource tied to a launched
// instance process. On Windows it is a kill-on-close Job Object; it is nil on
// other platforms.
type InstanceOwnership interface {
	Close() error
}

// LaunchResult describes a launched instance process.
type LaunchResult struct {
	PID              uint32
	ExecutablePath   string
	Port             uint16
	DashboardEnabled bool
	// Ownership carries the platform process ownership guard for this launch.
	Ownership InstanceOwnership
	// LaunchExited becomes true when the launched process exits.
	LaunchExited *atomic.Bool
}

// Launcher starts an instance process and waits for startup completion.
type Launcher func(ctx context.Context, instanceID string) (LaunchResult, error)

// RuntimeKind identifies the lifecycle phase of a tracked instance.
type RuntimeKind string

const (
	RuntimeStarting RuntimeKind = "starting"
	RuntimeLive     RuntimeKind = "live"
	RuntimeStopping RuntimeKind = "stopping"
)

// InstanceRuntimeInfo describes one instance's runtime state.
type InstanceRuntimeInfo struct {
	Kind             RuntimeKind
	Port             uint16
	DashboardEnabled bool
	StartedAtMs      *int64
}

// RestartInfo describes recorded crash signals for one instance.
type RestartInfo struct {
	LastExitReason string
	Attempts       uint32
	Completed      uint32
}

type slotKind int

const (
	slotGuard slotKind = iota
	slotStarting
	slotLive
	slotStopping
)

type instanceEntry struct {
	kind               slotKind
	resourceThresholds ResourceAlertThreshold
	resourceHistory    *ResourceHistory
	alertTracker       *alertTracker
	pid                uint32
	executablePath     string
	port               uint16
	dashboardEnabled   bool
	startedAt          time.Time
	startedAtMs        *int64
	ownership          InstanceOwnership
	launchExited       *atomic.Bool
}

func closeInstanceOwnership(ownership InstanceOwnership) {
	if ownership != nil {
		_ = ownership.Close()
	}
}

type restartTracker struct {
	lastExitReason string
	attempts       uint32
	completed      uint32
	cancelled      bool
}

// InstanceGuard prevents lifecycle operations on an instance until
// released.
type InstanceGuard struct {
	manager    *ProcessManager
	instanceID string
	once       sync.Once
}

// Release drops the guard. It is safe to call more than once.
func (g *InstanceGuard) Release() {
	if g == nil {
		return
	}
	g.once.Do(func() {
		g.manager.mu.Lock()
		defer g.manager.mu.Unlock()
		if entry, ok := g.manager.slots[g.instanceID]; ok && entry.kind == slotGuard {
			delete(g.manager.slots, g.instanceID)
		}
	})
}

// ProcessManager tracks per-instance lifecycle and CRUD guard state.
type ProcessManager struct {
	mu             sync.Mutex
	slots          map[string]instanceEntry
	restarts       map[string]*restartTracker
	shuttingDown   bool
	shutdownCtx    context.Context
	shutdownCancel context.CancelFunc
	launcher       Launcher
	runtimeEvents  chan struct{}
	monitorOnce    sync.Once
}

// NewManager creates an empty process manager.
func NewManager() *ProcessManager {
	ctx, cancel := context.WithCancel(context.Background())
	return &ProcessManager{
		slots:          map[string]instanceEntry{},
		restarts:       map[string]*restartTracker{},
		shutdownCtx:    ctx,
		shutdownCancel: cancel,
		runtimeEvents:  make(chan struct{}, 32),
	}
}

// SetLauncher installs the process launch implementation.
func (m *ProcessManager) SetLauncher(launcher Launcher) {
	m.mu.Lock()
	m.launcher = launcher
	m.mu.Unlock()
}

// SubscribeRuntimeEvents returns a channel notified after lifecycle changes.
func (m *ProcessManager) SubscribeRuntimeEvents() <-chan struct{} {
	return m.runtimeEvents
}

func (m *ProcessManager) notify() {
	select {
	case m.runtimeEvents <- struct{}{}:
	default:
	}
}

// StartMonitor starts the background liveness monitor once.
func (m *ProcessManager) StartMonitor() {
	m.monitorOnce.Do(func() {
		go func() {
			ticker := time.NewTicker(monitorInterval)
			defer ticker.Stop()
			for range ticker.C {
				m.monitorTick()
			}
		}()
	})
}

func autoRestartDelay(attempt uint32) time.Duration {
	shift := attempt
	if shift > 0 {
		shift--
	}
	if shift > 10 {
		shift = 10
	}
	delay := autoRestartBaseDelay * time.Duration(uint64(1)<<shift)
	if delay > autoRestartMaxDelay {
		return autoRestartMaxDelay
	}
	return delay
}

func (m *ProcessManager) ensureVacantLocked(id string) error {
	entry, exists := m.slots[id]
	if !exists {
		return nil
	}
	if entry.kind == slotGuard {
		return apperr.Process(fmt.Sprintf("Instance %s: another operation is in progress", id))
	}
	return apperr.InstanceRunning()
}

func (m *ProcessManager) checkActiveLocked(id string) error {
	if m.shuttingDown {
		return apperr.Process(fmt.Sprintf("Cannot operate on instance %s: application is shutting down", id))
	}
	return nil
}

// AcquireGuard prevents lifecycle operations on the instance until the
// returned guard is released.
func (m *ProcessManager) AcquireGuard(id string) (*InstanceGuard, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.checkActiveLocked(id); err != nil {
		return nil, err
	}
	if err := m.ensureVacantLocked(id); err != nil {
		return nil, err
	}
	m.slots[id] = instanceEntry{kind: slotGuard}
	return &InstanceGuard{manager: m, instanceID: id}, nil
}

// ActiveIDs returns the IDs of instances that are live or starting, in
// stable order.
func (m *ProcessManager) ActiveIDs() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := make([]string, 0, len(m.slots))
	for id, entry := range m.slots {
		if entry.kind == slotLive || entry.kind == slotStarting {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

// ForgetRestartTracking drops crash signals for an instance that no longer
// exists.
func (m *ProcessManager) ForgetRestartTracking(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.restarts, id)
}

// ClearCrashSignals drops recorded crash signals after a manual start or
// restart succeeds.
func (m *ProcessManager) ClearCrashSignals(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if tracker, ok := m.restarts[id]; ok {
		tracker.cancelled = false
		tracker.attempts = 0
		tracker.completed = 0
		tracker.lastExitReason = ""
	}
}

// GetRuntimeInfo returns the runtime state of every non-guarded slot.
func (m *ProcessManager) GetRuntimeInfo() map[string]InstanceRuntimeInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	info := make(map[string]InstanceRuntimeInfo, len(m.slots))
	for id, entry := range m.slots {
		switch entry.kind {
		case slotStarting:
			info[id] = InstanceRuntimeInfo{Kind: RuntimeStarting}
		case slotLive:
			info[id] = InstanceRuntimeInfo{
				Kind:             RuntimeLive,
				Port:             entry.port,
				DashboardEnabled: entry.dashboardEnabled,
				StartedAtMs:      entry.startedAtMs,
			}
		case slotStopping:
			info[id] = InstanceRuntimeInfo{
				Kind:             RuntimeStopping,
				Port:             entry.port,
				DashboardEnabled: entry.dashboardEnabled,
				StartedAtMs:      entry.startedAtMs,
			}
		}
	}
	return info
}

// GetRestartInfo returns crash-signal state for every tracked instance.
func (m *ProcessManager) GetRestartInfo() map[string]RestartInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	info := make(map[string]RestartInfo, len(m.restarts))
	for id, tracker := range m.restarts {
		info[id] = RestartInfo{
			LastExitReason: tracker.lastExitReason,
			Attempts:       tracker.attempts,
			Completed:      tracker.completed,
		}
	}
	return info
}

// SetLiveResourceThresholds updates the thresholds of a live instance. It
// reports whether a live slot existed.
func (m *ProcessManager) SetLiveResourceThresholds(id string, thresholds ResourceAlertThreshold) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.slots[id]
	if !ok || entry.kind != slotLive {
		return false
	}
	entry.resourceThresholds = thresholds
	if !thresholds.Enabled && entry.alertTracker != nil {
		entry.alertTracker.clear()
	}
	m.slots[id] = entry
	return true
}

// GetResourceHistory returns the retained resource samples for a live
// instance, oldest first.
func (m *ProcessManager) GetResourceHistory(id string) []ResourceSample {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.slots[id]
	if !ok || entry.kind != slotLive || entry.resourceHistory == nil {
		return []ResourceSample{}
	}
	result := make([]ResourceSample, len(entry.resourceHistory.samples))
	copy(result, entry.resourceHistory.samples)
	return result
}

func configuredResourceThresholds(instanceID string) ResourceAlertThreshold {
	manifest, err := config.LoadManifest()
	if err != nil {
		return DefaultResourceAlertThreshold()
	}
	instance, ok := manifest.Instances[instanceID]
	if !ok {
		return DefaultResourceAlertThreshold()
	}
	return ResourceAlertThresholdFromInstance(&instance)
}

// StartInstance launches an instance process under a Starting -> Live slot.
func checkPendingAutoBackup(id string) error {
	pending, err := backup.FindPendingAutoBackup(id)
	if err != nil {
		return err
	}
	if pending != nil {
		return apperr.Backup(i18n.Current().PendingAutoBackupStart(pending.Filename, pending.Path))
	}
	return nil
}

func (m *ProcessManager) StartInstance(id string) (uint16, error) {
	if err := checkPendingAutoBackup(id); err != nil {
		return 0, err
	}
	m.mu.Lock()
	if err := m.checkActiveLocked(id); err != nil {
		m.mu.Unlock()
		return 0, err
	}
	if err := m.ensureVacantLocked(id); err != nil {
		m.mu.Unlock()
		return 0, err
	}
	m.slots[id] = instanceEntry{kind: slotStarting}
	m.mu.Unlock()
	m.notify()
	return m.launchAndFinalize(id)
}

func (m *ProcessManager) launchAndFinalize(id string) (uint16, error) {
	m.mu.Lock()
	launcher := m.launcher
	shutdownCtx := m.shutdownCtx
	m.mu.Unlock()
	if launcher == nil {
		m.mu.Lock()
		delete(m.slots, id)
		m.mu.Unlock()
		m.notify()
		return 0, apperr.Process("Process launcher is not configured")
	}

	result, err := launcher(shutdownCtx, id)
	m.mu.Lock()
	shuttingDown := m.shuttingDown
	if shuttingDown {
		delete(m.slots, id)
		m.mu.Unlock()
		m.notify()
		if err == nil {
			slog.Info(fmt.Sprintf("Killing late-started instance %s (pid: %d) due to shutdown", id, result.PID))
			GracefulShutdown([]Target{{PID: result.PID, ExecutablePath: result.ExecutablePath}})
		}
		closeInstanceOwnership(result.Ownership)
		return 0, apperr.Process(fmt.Sprintf("Cannot start instance %s: application is shutting down", id))
	}
	if err != nil {
		delete(m.slots, id)
		m.mu.Unlock()
		m.notify()
		closeInstanceOwnership(result.Ownership)
		return 0, err
	}
	now := time.Now()
	startedAtMs := now.UnixMilli()
	thresholds := configuredResourceThresholds(id)
	m.slots[id] = instanceEntry{
		kind:               slotLive,
		resourceThresholds: thresholds,
		resourceHistory:    newResourceHistory(),
		alertTracker:       newAlertTracker(),
		pid:                result.PID,
		executablePath:     result.ExecutablePath,
		port:               result.Port,
		dashboardEnabled:   result.DashboardEnabled,
		startedAt:          now,
		startedAtMs:        &startedAtMs,
		ownership:          result.Ownership,
		launchExited:       result.LaunchExited,
	}
	m.mu.Unlock()
	m.notify()
	return result.Port, nil
}

func (m *ProcessManager) prepareStopLocked(id string) (Target, error) {
	entry, ok := m.slots[id]
	if !ok {
		return Target{}, apperr.InstanceNotRunning()
	}
	if entry.kind == slotGuard {
		return Target{}, apperr.Process(fmt.Sprintf("Instance %s: another operation is in progress", id))
	}
	switch entry.kind {
	case slotLive:
		entry.kind = slotStopping
		m.slots[id] = entry
		return Target{PID: entry.pid, ExecutablePath: entry.executablePath}, nil
	case slotStopping:
		return Target{}, apperr.Process(fmt.Sprintf("Instance %s is already stopping", id))
	case slotStarting:
		return Target{}, apperr.Process(fmt.Sprintf("Instance %s is still starting", id))
	default:
		return Target{}, apperr.InstanceNotRunning()
	}
}

func (m *ProcessManager) revertStop(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.slots[id]
	if !ok || entry.kind != slotStopping {
		return false
	}
	entry.kind = slotLive
	m.slots[id] = entry
	return true
}

func (m *ProcessManager) finalizeStop(id string) {
	m.mu.Lock()
	var ownership InstanceOwnership
	if entry, ok := m.slots[id]; ok {
		ownership = entry.ownership
	}
	delete(m.slots, id)
	delete(m.restarts, id)
	m.mu.Unlock()
	closeInstanceOwnership(ownership)
	m.notify()
}

func shutdownProcess(target Target) error {
	GracefulShutdown([]Target{target})
	if IsExpectedProcessAlive(target.PID, target.ExecutablePath) {
		return apperr.Process(fmt.Sprintf("Process %d is still alive after shutdown", target.PID))
	}
	return nil
}

// StopInstance gracefully stops a live instance.
func (m *ProcessManager) StopInstance(id string) error {
	m.mu.Lock()
	if err := m.checkActiveLocked(id); err != nil {
		m.mu.Unlock()
		return err
	}
	if tracker, ok := m.restarts[id]; ok {
		tracker.cancelled = true
	}
	target, err := m.prepareStopLocked(id)
	if err != nil {
		m.mu.Unlock()
		return err
	}
	m.mu.Unlock()
	m.notify()

	if err := shutdownProcess(target); err != nil {
		if m.revertStop(id) {
			m.notify()
		}
		return err
	}
	m.finalizeStop(id)
	return nil
}

// RestartInstance stops a live instance if needed and launches it again.
func (m *ProcessManager) RestartInstance(id string) (uint16, error) {
	if err := checkPendingAutoBackup(id); err != nil {
		return 0, err
	}
	m.mu.Lock()
	if err := m.checkActiveLocked(id); err != nil {
		m.mu.Unlock()
		return 0, err
	}
	var stopTarget *Target
	if entry, ok := m.slots[id]; ok {
		if entry.kind == slotLive {
			target, err := m.prepareStopLocked(id)
			if err != nil {
				m.mu.Unlock()
				return 0, err
			}
			stopTarget = &target
		} else if entry.kind == slotGuard || entry.kind == slotStarting || entry.kind == slotStopping {
			m.mu.Unlock()
			if entry.kind == slotGuard {
				return 0, apperr.Process(fmt.Sprintf("Instance %s: another operation is in progress", id))
			}
			if entry.kind == slotStarting {
				return 0, apperr.Process(fmt.Sprintf("Instance %s is still starting", id))
			}
			return 0, apperr.Process(fmt.Sprintf("Instance %s is already stopping", id))
		}
	} else {
		m.slots[id] = instanceEntry{kind: slotStarting}
	}
	m.mu.Unlock()

	if stopTarget != nil {
		m.notify()
		if err := shutdownProcess(*stopTarget); err != nil {
			slog.Error("Instance " + id + " shutdown failed during restart: " + err.Error())
			if m.revertStop(id) {
				m.notify()
			}
			return 0, err
		}
		m.mu.Lock()
		if m.shuttingDown {
			var ownership InstanceOwnership
			if entry, ok := m.slots[id]; ok {
				ownership = entry.ownership
			}
			delete(m.slots, id)
			m.mu.Unlock()
			closeInstanceOwnership(ownership)
			m.notify()
			return 0, apperr.Process(fmt.Sprintf("Cannot restart instance %s: application is shutting down", id))
		}
		var ownership InstanceOwnership
		if entry, ok := m.slots[id]; ok {
			ownership = entry.ownership
			entry.ownership = nil
			entry.launchExited = nil
			entry.kind = slotStarting
			m.slots[id] = entry
		}
		m.mu.Unlock()
		closeInstanceOwnership(ownership)
	}
	m.notify()
	return m.launchAndFinalize(id)
}

// Shutdown stops every running instance for application exit.
func (m *ProcessManager) Shutdown() {
	m.mu.Lock()
	m.shuttingDown = true
	targets := make([]Target, 0)
	ownerships := make([]InstanceOwnership, 0)
	for id, entry := range m.slots {
		if entry.kind == slotLive || entry.kind == slotStopping {
			targets = append(targets, Target{PID: entry.pid, ExecutablePath: entry.executablePath})
		}
		if entry.ownership != nil {
			ownerships = append(ownerships, entry.ownership)
		}
		delete(m.slots, id)
	}
	m.mu.Unlock()
	m.shutdownCancel()
	if len(targets) == 0 {
		for _, ownership := range ownerships {
			closeInstanceOwnership(ownership)
		}
		return
	}
	for _, target := range targets {
		slog.Info(fmt.Sprintf("Stopping instance process (pid: %d)", target.PID))
	}
	GracefulShutdown(targets)
	for _, ownership := range ownerships {
		closeInstanceOwnership(ownership)
	}
}

func (m *ProcessManager) monitorTick() {
	m.mu.Lock()
	if m.shuttingDown {
		m.mu.Unlock()
		return
	}
	stableIds := make([]string, 0)
	type liveSnapshot struct {
		id        string
		pid       uint32
		exe       string
		startedAt time.Time
	}
	snapshots := make([]liveSnapshot, 0, len(m.slots))
	for id, entry := range m.slots {
		if entry.kind != slotLive {
			continue
		}
		if !entry.startedAt.IsZero() && time.Since(entry.startedAt) >= autoRestartStableRun {
			stableIds = append(stableIds, id)
		}
		snapshots = append(snapshots, liveSnapshot{id: id, pid: entry.pid, exe: entry.executablePath, startedAt: entry.startedAt})
	}
	for _, id := range stableIds {
		if tracker, ok := m.restarts[id]; ok && tracker.attempts > 0 {
			slog.Info(fmt.Sprintf("Instance %s ran stably for over %ds, resetting auto-restart attempts", id, int(autoRestartStableRun.Seconds())))
			tracker.attempts = 0
			tracker.completed = 0
		}
	}
	m.mu.Unlock()

	for _, snapshot := range snapshots {
		if IsExpectedProcessAlive(snapshot.pid, snapshot.exe) {
			m.sampleResources(snapshot.id, snapshot.pid)
			continue
		}
		removed := false
		var ownership InstanceOwnership
		m.mu.Lock()
		if entry, ok := m.slots[snapshot.id]; ok && entry.kind == slotLive && entry.pid == snapshot.pid {
			ownership = entry.ownership
			delete(m.slots, snapshot.id)
			removed = true
		}
		m.mu.Unlock()
		if !removed {
			continue
		}
		closeInstanceOwnership(ownership)
		slog.Info(fmt.Sprintf("Removed dead process tracking entry for instance %s", snapshot.id))
		m.notify()
		m.handleUnexpectedExit(snapshot.id, fmt.Sprintf("process exited (pid %d)", snapshot.pid))
	}
}

func (m *ProcessManager) sampleResources(id string, pid uint32) {
	m.mu.Lock()
	entry, ok := m.slots[id]
	if !ok || entry.kind != slotLive || entry.pid != pid || entry.resourceHistory == nil {
		m.mu.Unlock()
		return
	}
	history := entry.resourceHistory
	meter := history.meter
	nextTick := history.diskSampleTick + 1
	lastDisk := history.lastDiskBytes
	m.mu.Unlock()

	cpuPercent, memoryBytes := sampleProcessResources(pid, &meter)
	diskBytes := lastDisk
	if isDiskSampleDue(nextTick) {
		if dir, err := paths.InstanceDir(id); err == nil {
			if sampled := computeDiskUsage(dir); sampled != nil {
				diskBytes = sampled
			}
		}
	}
	sample := ResourceSample{
		Timestamp:   unixSecondsNow(),
		CPUPercent:  cpuPercent,
		MemoryBytes: memoryBytes,
		DiskBytes:   diskBytes,
	}

	alerts := make([]ResourceAlertEvent, 0)
	m.mu.Lock()
	entry, ok = m.slots[id]
	if !ok || entry.kind != slotLive || entry.pid != pid || entry.resourceHistory == nil {
		m.mu.Unlock()
		return
	}
	entry.resourceHistory.meter = meter
	entry.resourceHistory.diskSampleTick = nextTick
	entry.resourceHistory.push(sample)
	if entry.alertTracker == nil {
		entry.alertTracker = newAlertTracker()
	}
	threshold := entry.resourceThresholds
	if !threshold.Enabled {
		entry.alertTracker.clear()
	} else {
		breached := make(map[string]bool)
		for _, metric := range threshold.breachedMetrics(sample) {
			breached[metric] = true
		}
		for _, metric := range []string{"cpu", "memory", "disk"} {
			if !entry.alertTracker.observe(metric, breached[metric]) {
				continue
			}
			value, valueOK := sampleMetric(sample, metric)
			limit, limitOK := threshold.thresholdFor(metric)
			if !valueOK || !limitOK {
				continue
			}
			alerts = append(alerts, ResourceAlertEvent{
				InstanceID: id,
				Metric:     metric,
				Value:      value,
				Threshold:  limit,
			})
		}
	}
	m.slots[id] = entry
	m.mu.Unlock()
	for _, alert := range alerts {
		events.Emit("resource-alert", alert)
		launcherNotify.NotifyResourceAlert(alert.InstanceID, alert.Metric, alert.Value, alert.Threshold)
	}
}

type instanceRestartEvent struct {
	InstanceID   string   `json:"instance_id"`
	InstanceName string   `json:"instance_name"`
	Attempt      uint32   `json:"attempt"`
	MaxRetries   uint32   `json:"max_retries"`
	WillRetry    bool     `json:"will_retry"`
	DelaySecs    uint64   `json:"delay_secs"`
	Reason       string   `json:"reason"`
	RecentLogs   []string `json:"recent_logs"`
}

// scheduledRestartAbortedLocked reports whether a queued auto-restart must be
// skipped. scheduled is the tracker captured when the restart was queued so an
// explicit stop still cancels it after finalizeStop drops the map entry.
func (m *ProcessManager) scheduledRestartAbortedLocked(id string, scheduled *restartTracker) bool {
	if m.shuttingDown || scheduled.cancelled {
		return true
	}
	_, exists := m.slots[id]
	return exists
}

func (m *ProcessManager) handleUnexpectedExit(id, reason string) {
	manifest, err := config.LoadManifest()
	if err != nil {
		slog.Warn("Cannot read instance config for auto-restart: " + err.Error())
		return
	}
	instance, ok := manifest.Instances[id]
	if !ok {
		return
	}
	if !instance.AutoRestartEnabled {
		m.mu.Lock()
		tracker := m.restarts[id]
		if tracker == nil {
			tracker = &restartTracker{}
			m.restarts[id] = tracker
		}
		tracker.cancelled = false
		tracker.lastExitReason = reason
		tracker.attempts = 0
		tracker.completed = 0
		m.mu.Unlock()
		return
	}
	maxRetries := instance.AutoRestartMaxRetries
	if maxRetries < 1 {
		maxRetries = 1
	}
	notify := instance.AutoRestartNotify
	m.mu.Lock()
	if m.shuttingDown {
		m.mu.Unlock()
		return
	}
	tracker := m.restarts[id]
	if tracker == nil {
		tracker = &restartTracker{}
		m.restarts[id] = tracker
	}
	tracker.cancelled = false
	tracker.lastExitReason = reason
	tracker.attempts++
	attempt := tracker.attempts
	m.mu.Unlock()

	delay := autoRestartDelay(attempt)
	willRetry := attempt <= maxRetries
	slog.Warn(fmt.Sprintf("Instance %s exited unexpectedly (attempt %d/%d, reason: %s)", id, attempt, maxRetries, redact.Text(reason)))
	if notify {
		launcherNotify.NotifyInstanceExit(instance.Name, reason, attempt, maxRetries, willRetry)
		events.Emit("instance-restart", instanceRestartEvent{
			InstanceID:   id,
			InstanceName: instance.Name,
			Attempt:      attempt,
			MaxRetries:   maxRetries,
			WillRetry:    willRetry,
			DelaySecs:    uint64(delay / time.Second),
			Reason:       reason,
			RecentLogs:   logbus.RecentTail(id, logbus.DiagnosticTailLines),
		})
	}
	if !willRetry {
		slog.Warn(fmt.Sprintf("Instance %s exceeded the maximum auto-restart retries (%d), not restarting again", id, maxRetries))
		return
	}

	scheduled := tracker
	go func() {
		time.Sleep(delay)
		m.mu.Lock()
		abort := m.scheduledRestartAbortedLocked(id, scheduled)
		m.mu.Unlock()
		if abort {
			slog.Info("Skipping scheduled auto-restart for instance " + id)
			return
		}
		if manifest, err := config.LoadManifest(); err == nil {
			if record, ok := manifest.Instances[id]; ok {
				if !record.AutoRestartEnabled {
					slog.Info("Auto-restart for instance " + id + " was disabled, skipping")
					return
				}
			} else {
				return
			}
		}
		if _, err := m.StartInstance(id); err != nil {
			slog.Warn("Scheduled auto-restart failed to launch instance " + id + ": " + redact.Text(err.Error()))
			m.handleUnexpectedExit(id, launchFailurePrefix+err.Error())
		} else {
			m.mu.Lock()
			if tracker, ok := m.restarts[id]; ok {
				tracker.completed++
			}
			m.mu.Unlock()
		}
	}()
}
