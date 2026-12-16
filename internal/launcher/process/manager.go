// Package process manages the running AstrBot instance processes and their
// lifecycle state.
package process

import (
	"fmt"
	"sort"
	"sync"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
)

// slotKind records what occupies an instance slot.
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
}

// restartTracker records crash signals used by auto-restart handling.
type restartTracker struct {
	lastExitReason string
	attempts       uint32
	completed      uint32
	cancelled      bool
}

// ProcessManager tracks per-instance lifecycle and CRUD guard state.
type ProcessManager struct {
	mu           sync.Mutex
	slots        map[string]instanceEntry
	restarts     map[string]*restartTracker
	shuttingDown bool
}

// NewManager creates an empty process manager.
func NewManager() *ProcessManager {
	return &ProcessManager{
		slots:    make(map[string]instanceEntry),
		restarts: make(map[string]*restartTracker),
	}
}

// ForgetRestartTracking drops crash signals for an instance that no longer
// exists.
func (m *ProcessManager) ForgetRestartTracking(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.restarts, id)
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

func (m *ProcessManager) ensureVacant(id string) error {
	entry, exists := m.slots[id]
	if !exists {
		return nil
	}
	if entry.kind == slotGuard {
		return apperr.Process(fmt.Sprintf("Instance %s: another operation is in progress", id))
	}
	return apperr.InstanceRunning()
}

// AcquireGuard prevents lifecycle operations on the instance until the
// returned guard is released.
func (m *ProcessManager) AcquireGuard(id string) (*InstanceGuard, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.shuttingDown {
		return nil, apperr.Process(fmt.Sprintf("Cannot operate on instance %s: application is shutting down", id))
	}
	if err := m.ensureVacant(id); err != nil {
		return nil, err
	}
	m.slots[id] = instanceEntry{kind: slotGuard}
	return &InstanceGuard{manager: m, instanceID: id}, nil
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
	m.slots[id] = entry
	return true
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
