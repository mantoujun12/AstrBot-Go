package process

import "testing"

func TestScheduledAutoRestartAbortsAfterExplicitStopClearsTracker(t *testing.T) {
	manager := NewManager()
	scheduled := &restartTracker{}
	manager.mu.Lock()
	manager.restarts["abc"] = scheduled
	manager.mu.Unlock()

	manager.mu.Lock()
	if manager.scheduledRestartAbortedLocked("abc", scheduled) {
		manager.mu.Unlock()
		t.Fatal("scheduled auto-restart was aborted before cancellation")
	}
	// StopInstance marks the tracker cancelled and finalizeStop removes the
	// tracker from the restarts map.
	scheduled.cancelled = true
	delete(manager.restarts, "abc")
	aborted := manager.scheduledRestartAbortedLocked("abc", scheduled)
	manager.mu.Unlock()
	if !aborted {
		t.Fatal("scheduled auto-restart was not aborted after explicit stop")
	}
}

func TestAcquireGuardBlocksOverlappingOperationsUntilReleased(t *testing.T) {
	manager := NewManager()

	guard, err := manager.AcquireGuard("abc")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.AcquireGuard("abc"); err == nil {
		t.Fatal("second guard for the same instance was allowed")
	}

	guard.Release()
	guard.Release()

	next, err := manager.AcquireGuard("abc")
	if err != nil {
		t.Fatalf("guard after release failed: %v", err)
	}
	next.Release()
}
