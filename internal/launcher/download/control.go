package download

import (
	"context"
	"sync"
	"time"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
)

type ControlState int

const (
	ControlRunning ControlState = iota
	ControlPaused
	ControlCancelled
)

type Control struct {
	mu      sync.Mutex
	state   ControlState
	changed chan struct{}
}

func (c *Control) signalLocked() {
	close(c.changed)
	c.changed = make(chan struct{})
}

func (c *Control) State() ControlState {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state
}

func (c *Control) Pause() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state == ControlCancelled {
		return apperr.DownloadCancelled()
	}
	if c.state != ControlPaused {
		c.state = ControlPaused
		c.signalLocked()
	}
	return nil
}

func (c *Control) Resume() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state == ControlCancelled {
		return apperr.DownloadCancelled()
	}
	if c.state != ControlRunning {
		c.state = ControlRunning
		c.signalLocked()
	}
	return nil
}

func (c *Control) Cancel() {
	c.mu.Lock()
	if c.state != ControlCancelled {
		c.state = ControlCancelled
		c.signalLocked()
	}
	c.mu.Unlock()
}

func (c *Control) WaitForChange(ctx context.Context) error {
	c.mu.Lock()
	ch := c.changed
	c.mu.Unlock()
	timer := time.NewTimer(100 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-ch:
		return nil
	case <-timer.C:
		return nil
	}
}

var (
	controlMu      sync.Mutex
	activeControls = map[string]*Control{}
)

func Acquire(id string) (*Control, error) {
	controlMu.Lock()
	defer controlMu.Unlock()
	if _, ok := activeControls[id]; ok {
		return nil, apperr.Other("A download for this item is already in progress")
	}
	control := &Control{changed: make(chan struct{})}
	activeControls[id] = control
	return control, nil
}

func Release(id string) {
	controlMu.Lock()
	delete(activeControls, id)
	controlMu.Unlock()
}

func IsActive(id string) bool {
	controlMu.Lock()
	defer controlMu.Unlock()
	_, ok := activeControls[id]
	return ok
}

func PauseControl(id string) error {
	controlMu.Lock()
	control := activeControls[id]
	controlMu.Unlock()
	if control == nil {
		return apperr.Other("The download is not running")
	}
	return control.Pause()
}

func ResumeControl(id string) error {
	controlMu.Lock()
	control := activeControls[id]
	controlMu.Unlock()
	if control == nil {
		return apperr.Other("The download is not running")
	}
	return control.Resume()
}

func CancelControl(id string) {
	controlMu.Lock()
	control := activeControls[id]
	controlMu.Unlock()
	if control != nil {
		control.Cancel()
	}
}
