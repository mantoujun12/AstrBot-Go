package lifecycle

import (
	"context"
	"log/slog"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
)

type restoreDeps struct {
	loadConfig    func() (config.AppConfig, error)
	loadManifest  func() (config.AppManifest, error)
	clearSnapshot func() error
	start         func(context.Context, string) error
}

type persistDeps struct {
	loadConfig func() (config.AppConfig, error)
	activeIDs  func() []string
	save       func([]string) error
}

// PersistActiveInstances records the currently active instance IDs when state
// persistence is enabled. It runs before process shutdown clears the slots.
func PersistActiveInstances(manager *process.ProcessManager) {
	if manager == nil {
		return
	}
	persistTrackedInstances(persistDeps{
		loadConfig: config.LoadConfig,
		activeIDs:  manager.ActiveIDs,
		save: func(ids []string) error {
			return config.WithManifestMut(func(manifest *config.AppManifest) error {
				manifest.TrackedInstancesSnapshot = ids
				return nil
			})
		},
	})
}

func persistTrackedInstances(deps persistDeps) {
	cfg, err := deps.loadConfig()
	if err != nil {
		slog.Warn("Failed to load config for active instance persistence: " + err.Error())
		return
	}
	if !cfg.PersistInstanceState {
		return
	}
	ids := append([]string{}, deps.activeIDs()...)
	if err := deps.save(ids); err != nil {
		slog.Warn("Failed to persist active instances: " + err.Error())
	}
}

// RestoreInstances launches the saved tracked instances in the background and
// clears the snapshot after the restoration attempt. Startup is never blocked.
func RestoreInstances(ctx context.Context, manager *process.ProcessManager) {
	if manager == nil {
		return
	}
	go restoreInstances(ctx, manager)
}

func restoreInstances(ctx context.Context, manager *process.ProcessManager) {
	if ctx == nil {
		ctx = context.Background()
	}
	restoreTrackedInstances(ctx, restoreDeps{
		loadConfig:   config.LoadConfig,
		loadManifest: config.LoadManifest,
		clearSnapshot: func() error {
			return config.WithManifestMut(func(manifest *config.AppManifest) error {
				manifest.TrackedInstancesSnapshot = []string{}
				return nil
			})
		},
		start: func(_ context.Context, id string) error {
			_, err := manager.StartInstance(id)
			return err
		},
	})
}

func restoreTrackedInstances(ctx context.Context, deps restoreDeps) {
	if ctx == nil {
		ctx = context.Background()
	}
	cfg, err := deps.loadConfig()
	if err != nil {
		slog.Warn("Failed to load config for instance restore: " + err.Error())
		return
	}
	if !cfg.PersistInstanceState {
		return
	}
	manifest, err := deps.loadManifest()
	if err != nil {
		slog.Warn("Failed to load manifest for instance restore: " + err.Error())
		return
	}
	ids := append([]string(nil), manifest.TrackedInstancesSnapshot...)
	if len(ids) == 0 {
		return
	}
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			break
		}
		slog.Info("Restoring instance: " + id)
		if err := deps.start(ctx, id); err != nil {
			slog.Warn("Failed to restore instance " + id + ": " + err.Error())
		}
	}
	if err := deps.clearSnapshot(); err != nil {
		slog.Warn("Failed to clear tracked instance snapshot: " + err.Error())
	}
}
