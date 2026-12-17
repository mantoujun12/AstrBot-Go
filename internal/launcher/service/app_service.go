package service

import (
	"context"
	"log/slog"
	"sort"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/backup"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/component"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/events"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/instance"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/updater"
)

// AppSnapshot is the full launcher state delivered to the frontend.
type AppSnapshot struct {
	Instances               []instance.InstanceStatus    `json:"instances"`
	Versions                []config.InstalledVersion    `json:"versions"`
	Backups                 []backup.Info                `json:"backups"`
	Components              component.ComponentsSnapshot `json:"components"`
	Config                  config.AppConfig             `json:"config"`
	ProxyPasswordConfigured bool                         `json:"proxy_password_configured"`
	DataDir                 string                       `json:"data_dir"`
}

// AppService exposes the initial application snapshot.
type AppService struct {
	process          *process.ProcessManager
	snapshotListener func([]instance.InstanceStatus)
}

// NewAppService creates the app service backed by the shared process
// manager. When a tray service is supplied it receives runtime snapshots.
func NewAppService(manager *process.ProcessManager, tray ...*TrayService) *AppService {
	service := &AppService{process: manager}
	if len(tray) > 0 && tray[0] != nil {
		service.setSnapshotListener(tray[0].syncFromInstances)
	}
	return service
}

func (s *AppService) setSnapshotListener(listener func([]instance.InstanceStatus)) {
	s.snapshotListener = listener
}

type instancesSnapshotPayload struct {
	Instances []instance.InstanceStatus `json:"instances"`
}

// ServiceStartup starts forwarding runtime state changes as
// instances-snapshot events.
func (s *AppService) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	if s.process == nil {
		return nil
	}
	go func() {
		for range s.process.SubscribeRuntimeEvents() {
			manifest, err := config.LoadManifest()
			if err != nil {
				slog.Warn("Failed to build instances snapshot for event: " + err.Error())
				continue
			}
			instances := instance.ListInstances(s.process, &manifest)
			if s.snapshotListener != nil {
				s.snapshotListener(instances)
			}
			events.Emit("instances-snapshot", instancesSnapshotPayload{
				Instances: instances,
			})
		}
	}()
	return nil
}

func parseSnapshotSemver(value string) (string, bool) {
	stripped := strings.TrimLeft(value, "v")
	candidate := "v" + stripped
	return candidate, semver.IsValid(candidate)
}

func sortInstalledVersionsSemver(versions []config.InstalledVersion) {
	sort.SliceStable(versions, func(i, j int) bool {
		a := versions[i].Version
		b := versions[j].Version
		va, oka := parseSnapshotSemver(a)
		vb, okb := parseSnapshotSemver(b)
		switch {
		case oka && okb:
			return semver.Compare(vb, va) < 0
		case oka:
			return true
		case okb:
			return false
		default:
			return b < a
		}
	})
}

func applyUVFallback(cfg *config.AppConfig) {
	if !cfg.UseUvForDeps || component.IsUVInstalled() {
		return
	}
	cfg.UseUvForDeps = false
	if err := config.WithConfigMut(func(stored *config.AppConfig) error {
		if stored.UseUvForDeps {
			stored.UseUvForDeps = false
		}
		return nil
	}); err != nil {
		slog.Warn("Failed to persist uv fallback to pip: " + err.Error())
	}
}

// GetAppSnapshot assembles instances, versions, backups, components, and
// sanitized configuration for the frontend.
func (s *AppService) GetAppSnapshot() (AppSnapshot, error) {
	cfg, err := config.LoadConfig()
	if err != nil {
		return AppSnapshot{}, err
	}
	manifest, err := config.LoadManifest()
	if err != nil {
		return AppSnapshot{}, err
	}
	instances := instance.ListInstances(s.process, &manifest)
	backups, err := backup.ListBackups()
	if err != nil {
		return AppSnapshot{}, err
	}
	components := component.BuildComponentsSnapshot()

	proxyPasswordConfigured := cfg.EffectiveProxyPassword() != ""
	cfgForSnapshot := cfg
	cfgForSnapshot.ProxyPassword = ""
	cfgForSnapshot.ProxyPasswordCleared = false
	applyUVFallback(&cfgForSnapshot)

	versions := make([]config.InstalledVersion, len(manifest.InstalledVersions))
	copy(versions, manifest.InstalledVersions)
	sortInstalledVersionsSemver(versions)

	dataDir, err := paths.DataDir()
	if err != nil {
		return AppSnapshot{}, apperr.Io(err.Error())
	}

	return AppSnapshot{
		Instances:               instances,
		Versions:                versions,
		Backups:                 backups,
		Components:              components,
		Config:                  cfgForSnapshot,
		ProxyPasswordConfigured: proxyPasswordConfigured,
		DataDir:                 dataDir,
	}, nil
}

// GetAppVersion returns the launcher version string.
func (s *AppService) GetAppVersion() string { return updater.Version }
