package lifecycle

import (
	"context"
	"errors"
	"testing"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
)

func TestPersistTrackedInstancesHonorsToggleAndRepeats(t *testing.T) {
	saved := 0
	var got []string
	deps := persistDeps{
		loadConfig: func() (config.AppConfig, error) {
			return config.AppConfig{PersistInstanceState: false}, nil
		},
		activeIDs: func() []string { return []string{"a"} },
		save: func(ids []string) error {
			saved++
			got = ids
			return nil
		},
	}
	persistTrackedInstances(deps)
	if saved != 0 {
		t.Fatal("persistence ran while disabled")
	}

	deps.loadConfig = func() (config.AppConfig, error) {
		return config.AppConfig{PersistInstanceState: true}, nil
	}
	deps.activeIDs = func() []string { return []string{"a", "b"} }
	persistTrackedInstances(deps)
	persistTrackedInstances(deps)
	if saved != 2 {
		t.Fatalf("save calls = %d, want 2", saved)
	}
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("persisted ids = %v", got)
	}
}

func TestRestoreTrackedInstancesClearsSnapshotAfterAttempt(t *testing.T) {
	var started []string
	cleared := 0
	deps := restoreDeps{
		loadConfig: func() (config.AppConfig, error) {
			return config.AppConfig{PersistInstanceState: true}, nil
		},
		loadManifest: func() (config.AppManifest, error) {
			return config.AppManifest{TrackedInstancesSnapshot: []string{"a", "b", "c"}}, nil
		},
		start: func(_ context.Context, id string) error {
			started = append(started, id)
			if id == "b" {
				return errors.New("boom")
			}
			return nil
		},
		clearSnapshot: func() error {
			cleared++
			return nil
		},
	}
	restoreTrackedInstances(context.Background(), deps)
	if len(started) != 3 || started[0] != "a" || started[1] != "b" || started[2] != "c" {
		t.Fatalf("started = %v", started)
	}
	if cleared != 1 {
		t.Fatalf("clear calls = %d, want 1", cleared)
	}

	// A second run with an empty snapshot must not start or clear anything.
	deps.loadManifest = func() (config.AppManifest, error) {
		return config.AppManifest{TrackedInstancesSnapshot: []string{}}, nil
	}
	restoreTrackedInstances(context.Background(), deps)
	if len(started) != 3 || cleared != 1 {
		t.Fatalf("empty snapshot ran restore: started=%v cleared=%d", started, cleared)
	}
}

func TestRestoreTrackedInstancesSkipsWhenDisabled(t *testing.T) {
	started := 0
	cleared := 0
	restoreTrackedInstances(context.Background(), restoreDeps{
		loadConfig: func() (config.AppConfig, error) {
			return config.AppConfig{PersistInstanceState: false}, nil
		},
		loadManifest: func() (config.AppManifest, error) {
			return config.AppManifest{TrackedInstancesSnapshot: []string{"a"}}, nil
		},
		start: func(context.Context, string) error {
			started++
			return nil
		},
		clearSnapshot: func() error {
			cleared++
			return nil
		},
	})
	if started != 0 || cleared != 0 {
		t.Fatalf("disabled restore started=%d cleared=%d", started, cleared)
	}
}

func TestRestoreTrackedInstancesStopsOnCancelledContextButClearsSnapshot(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started := 0
	cleared := 0
	restoreTrackedInstances(ctx, restoreDeps{
		loadConfig: func() (config.AppConfig, error) {
			return config.AppConfig{PersistInstanceState: true}, nil
		},
		loadManifest: func() (config.AppManifest, error) {
			return config.AppManifest{TrackedInstancesSnapshot: []string{"a"}}, nil
		},
		start: func(context.Context, string) error {
			started++
			return nil
		},
		clearSnapshot: func() error {
			cleared++
			return nil
		},
	})
	if started != 0 || cleared != 1 {
		t.Fatalf("cancelled restore started=%d cleared=%d", started, cleared)
	}
}
