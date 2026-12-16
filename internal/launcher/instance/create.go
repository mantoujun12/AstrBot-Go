package instance

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
)

func ensureVersionInstalled(manifest *config.AppManifest, version string) error {
	for _, installed := range manifest.InstalledVersions {
		if installed.Version == version {
			return nil
		}
	}
	return apperr.VersionNotFound(version)
}

func formatCreatedAt(now time.Time) string {
	return now.UTC().Format("2006-01-02T15:04:05.999999999-07:00")
}

func defaultInstanceRecord(name, version string, port uint16, createdAt string) config.InstanceConfig {
	defaults := process.DefaultResourceAlertThreshold()
	return config.InstanceConfig{
		Name:                     name,
		Version:                  version,
		Host:                     config.DefaultInstanceHost,
		Port:                     port,
		CreatedAt:                createdAt,
		CheckUpdateEnabled:       true,
		ResourceAlertCPUPercent:  &defaults.CPUPercent,
		ResourceAlertMemoryBytes: &defaults.MemoryBytes,
		ResourceAlertDiskBytes:   &defaults.DiskBytes,
		ResourceAlertEnabled:     defaults.Enabled,
		AutoRestartEnabled:       false,
		AutoRestartMaxRetries:    3,
		AutoRestartNotify:        true,
		DashboardUsername:        "",
		DashboardPassword:        "",
	}
}

// CreateInstance registers a new instance record and creates its directory.
// The version must already be present in the manifest's installed versions.
func CreateInstance(name, version string, port uint16) error {
	slog.Info(fmt.Sprintf("Creating instance '%s' with version %s", name, version))
	manifest, err := config.LoadManifest()
	if err != nil {
		return err
	}
	if err := ensureVersionInstalled(&manifest, version); err != nil {
		return err
	}

	appConfig, err := config.LoadConfig()
	if err != nil {
		return err
	}
	useShortID := appConfig.UseShortInstanceId
	createdAt := formatCreatedAt(time.Now())

	return config.WithManifestMut(func(manifest *config.AppManifest) error {
		if err := ensureVersionInstalled(manifest, version); err != nil {
			return err
		}

		instancesDir, err := paths.InstancesDir()
		if err != nil {
			return err
		}
		if err := os.MkdirAll(instancesDir, 0o755); err != nil {
			return apperr.Io(fmt.Sprintf("Failed to create instances dir: %v", err))
		}

		// Check both manifest entries and orphan directories. Exclusive
		// creation also prevents reusing an existing directory on Windows.
		var key string
		for {
			id, err := NewInstanceID(useShortID)
			if err != nil {
				return apperr.Io(err.Error())
			}
			if _, exists := manifest.Instances[id]; exists {
				continue
			}
			err = os.Mkdir(filepath.Join(instancesDir, id), 0o755)
			if err == nil {
				key = id
				break
			}
			if os.IsExist(err) {
				continue
			}
			return apperr.Io(fmt.Sprintf("Failed to create instance dir: %v", err))
		}

		manifest.Instances[key] = defaultInstanceRecord(name, version, port, createdAt)
		return nil
	})
}
