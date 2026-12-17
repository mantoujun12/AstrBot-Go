package instance

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/backup"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/i18n"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/secrets"
)

// UpdateInstanceRequest mirrors the frontend update payload. Nil fields keep
// their stored values; empty dashboard credentials clear those fields.
type UpdateInstanceRequest struct {
	Name                  *string `json:"name,omitempty"`
	Version               *string `json:"version,omitempty"`
	Host                  *string `json:"host,omitempty"`
	Port                  *uint16 `json:"port,omitempty"`
	CheckUpdateEnabled    *bool   `json:"checkUpdateEnabled,omitempty"`
	AutoRestartEnabled    *bool   `json:"autoRestartEnabled,omitempty"`
	AutoRestartMaxRetries *uint32 `json:"autoRestartMaxRetries,omitempty"`
	AutoRestartNotify     *bool   `json:"autoRestartNotify,omitempty"`
	DashboardUsername     *string `json:"dashboardUsername,omitempty"`
	DashboardPassword     *string `json:"dashboardPassword,omitempty"`
}

func updateInstanceConfig(instanceID string, request UpdateInstanceRequest, versionOverride *string) error {
	return config.WithManifestMut(func(manifest *config.AppManifest) error {
		instance, ok := manifest.Instances[instanceID]
		if !ok {
			return apperr.InstanceNotFound(instanceID)
		}
		if request.Name != nil {
			instance.Name = *request.Name
		}
		version := request.Version
		if versionOverride != nil {
			version = versionOverride
		}
		if version != nil {
			instance.Version = *version
		}
		if request.Host != nil {
			instance.Host = NormalizeInstanceHost(*request.Host)
		}
		if request.Port != nil {
			instance.Port = *request.Port
		}
		if request.CheckUpdateEnabled != nil {
			instance.CheckUpdateEnabled = *request.CheckUpdateEnabled
		}
		if request.AutoRestartEnabled != nil {
			instance.AutoRestartEnabled = *request.AutoRestartEnabled
		}
		if request.AutoRestartMaxRetries != nil {
			retries := *request.AutoRestartMaxRetries
			if retries < 1 {
				retries = 1
			}
			if retries > 20 {
				retries = 20
			}
			instance.AutoRestartMaxRetries = retries
		}
		if request.AutoRestartNotify != nil {
			instance.AutoRestartNotify = *request.AutoRestartNotify
		}
		if request.DashboardUsername != nil {
			instance.DashboardUsername = strings.TrimSpace(*request.DashboardUsername)
		}
		if request.DashboardPassword != nil {
			key := secrets.InstanceDashboardPasswordKey(instanceID)
			if *request.DashboardPassword == "" {
				secrets.DeleteSecret(key)
				instance.DashboardPassword = ""
			} else if secrets.StoreSecret(key, *request.DashboardPassword) {
				instance.DashboardPassword = ""
			} else {
				instance.DashboardPassword = *request.DashboardPassword
			}
		}
		manifest.Instances[instanceID] = instance
		return nil
	})
}

// UpdateInstance applies instance settings and runs the full version-change
// pipeline (backup, clean, deploy, restore, WebUI, config commit).
func UpdateInstance(ctx context.Context, instanceID string, request UpdateInstanceRequest) error {
	if err := ValidateInstanceID(instanceID); err != nil {
		return err
	}
	manifest, err := config.LoadManifest()
	if err != nil {
		return err
	}
	existing, ok := manifest.Instances[instanceID]
	if !ok {
		return apperr.InstanceNotFound(instanceID)
	}
	var newVersion *string
	if request.Version != nil && *request.Version != existing.Version {
		if _, installed := findInstalledVersion(&manifest, *request.Version); !installed {
			return apperr.VersionNotFound(*request.Version)
		}
		value := *request.Version
		newVersion = &value
	}

	if newVersion != nil {
		pending, pendingErr := backup.FindPendingAutoBackup(instanceID)
		if pendingErr != nil {
			return pendingErr
		}
		if pending != nil {
			return apperr.Backup(i18n.Current().PendingAutoBackupUpdate(pending.Filename, pending.Path))
		}
	}

	if newVersion == nil {
		return updateInstanceConfig(instanceID, request, nil)
	}

	slog.Info("Updating instance " + instanceID + " to version " + *newVersion)
	coreDir, err := paths.InstanceCoreDir(instanceID)
	if err != nil {
		return apperr.Io(err.Error())
	}
	venvDir, err := paths.InstanceVenvDir(instanceID)
	if err != nil {
		return apperr.Io(err.Error())
	}
	if err := EmitDeployProgress(instanceID, "backup", "BackingUpData", 5); err != nil {
		return err
	}
	var backupPath string
	dataDir := filepath.Join(coreDir, "data")
	if info, statErr := os.Stat(dataDir); statErr == nil && info.IsDir() {
		created, backupErr := backup.CreateBackup(instanceID, true, nil)
		if backupErr != nil {
			return backupErr
		}
		backupPath = created
	}
	if err := EmitDeployProgress(instanceID, "backup", "DataBackupDone", 10); err != nil {
		return err
	}
	if _, statErr := os.Stat(coreDir); statErr == nil {
		if err := os.RemoveAll(coreDir); err != nil {
			return apperr.Io(fmt.Sprintf("Failed to remove core directory %s: %v", redact.PathName(coreDir), err))
		}
	}
	if _, statErr := os.Stat(venvDir); statErr == nil {
		if err := os.RemoveAll(venvDir); err != nil {
			return apperr.Io(fmt.Sprintf("Failed to remove venv directory %s: %v", redact.PathName(venvDir), err))
		}
	}
	if err := DeployInstanceCoreWithVersion(ctx, instanceID, *newVersion); err != nil {
		return err
	}
	if backupPath != "" {
		if err := EmitDeployProgress(instanceID, "restore", "RestoringData", 92); err != nil {
			return err
		}
		if err := backup.RestoreDataToInstance(backupPath, instanceID); err != nil {
			return apperr.Backup(i18n.Current().AutoBackupRestoreFailed(backupPath, err.Error()))
		}
		if err := EmitDeployProgress(instanceID, "restore", "DataRestored", 95); err != nil {
			return err
		}
	}
	if err := EnsureWebUIForVersionAfterRestore(ctx, instanceID, *newVersion); err != nil {
		return err
	}
	if err := updateInstanceConfig(instanceID, request, newVersion); err != nil {
		return err
	}
	return EmitDeployProgress(instanceID, "done", "UpdateDone", 100)
}
