package process

import "testing"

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
