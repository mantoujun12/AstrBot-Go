package instance

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/secrets"
)

// DeleteInstance removes the manifest record, its stored dashboard password,
// and its instance directory. Callers must ensure the instance is not running.
func DeleteInstance(instanceID string) error {
	if err := ValidateInstanceID(instanceID); err != nil {
		return err
	}
	slog.Info("Deleting instance " + instanceID)

	if err := config.WithManifestMut(func(manifest *config.AppManifest) error {
		if _, exists := manifest.Instances[instanceID]; !exists {
			return apperr.InstanceNotFound(instanceID)
		}
		delete(manifest.Instances, instanceID)
		return nil
	}); err != nil {
		return err
	}

	deleteInstanceSecrets(instanceID)

	instanceDir, err := paths.InstanceDir(instanceID)
	if err != nil {
		return apperr.Io(err.Error())
	}
	if _, err := os.Stat(instanceDir); err == nil {
		if err := os.RemoveAll(instanceDir); err != nil {
			slog.Warn(fmt.Sprintf("Failed to remove instance directory %s: %v", redact.PathName(instanceDir), err))
		}
	}
	return nil
}

// deleteInstanceSecrets removes every keychain entry owned by an instance.
// Best effort: a keychain failure must not block instance deletion.
func deleteInstanceSecrets(instanceID string) {
	secrets.DeleteSecret(secrets.InstanceDashboardPasswordKey(instanceID))
}
