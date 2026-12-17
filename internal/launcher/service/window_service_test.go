package service

import (
	"path/filepath"
	"testing"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/windowstate"
)

func TestServiceShutdownRunsCleanupOnce(t *testing.T) {
	cleanups := 0
	service := NewWindowService(nil, WindowServiceOptions{
		Store:         windowstate.NewStoreAt(filepath.Join(t.TempDir(), ".window-state.json")),
		Cleanup:       func() { cleanups++ },
		FallbackDelay: -1,
	})
	if err := service.ServiceShutdown(); err != nil {
		t.Fatal(err)
	}
	if err := service.ServiceShutdown(); err != nil {
		t.Fatal(err)
	}
	if cleanups != 1 {
		t.Fatalf("cleanup calls = %d, want 1", cleanups)
	}
	if !service.quitting.Load() {
		t.Fatal("shutdown did not mark the service as quitting")
	}
}
