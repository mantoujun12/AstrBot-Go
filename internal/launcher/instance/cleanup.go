package instance

import (
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

// ClearInstanceData removes an instance's core/data directory.
func ClearInstanceData(instanceID string) error {
	if err := ValidateInstanceID(instanceID); err != nil {
		return err
	}
	coreDir, err := paths.InstanceCoreDir(instanceID)
	if err != nil {
		return apperr.Io(err.Error())
	}
	dataDir := filepath.Join(coreDir, "data")
	if _, err := os.Stat(dataDir); err == nil {
		if err := os.RemoveAll(dataDir); err != nil {
			return apperr.Io(fmt.Sprintf("Failed to clear data: %v", err))
		}
	}
	return nil
}

// ClearInstanceVenv removes an instance's virtual environment.
func ClearInstanceVenv(instanceID string) error {
	if err := ValidateInstanceID(instanceID); err != nil {
		return err
	}
	venvDir, err := paths.InstanceVenvDir(instanceID)
	if err != nil {
		return apperr.Io(err.Error())
	}
	if _, err := os.Stat(venvDir); err == nil {
		if err := os.RemoveAll(venvDir); err != nil {
			return apperr.Io(fmt.Sprintf("Failed to clear venv: %v", err))
		}
	}
	return nil
}

// ClearPycache removes Python bytecode caches from an instance's core and
// virtual environment directories.
func ClearPycache(instanceID string) error {
	if err := ValidateInstanceID(instanceID); err != nil {
		return err
	}
	coreDir, err := paths.InstanceCoreDir(instanceID)
	if err != nil {
		return apperr.Io(err.Error())
	}
	venvDir, err := paths.InstanceVenvDir(instanceID)
	if err != nil {
		return apperr.Io(err.Error())
	}
	if _, err := os.Stat(coreDir); err == nil {
		if err := clearPycacheRecursive(coreDir); err != nil {
			return err
		}
	}
	if _, err := os.Stat(venvDir); err == nil {
		if err := clearPycacheRecursive(venvDir); err != nil {
			return err
		}
	}
	return nil
}

func clearPycacheRecursive(dir string) error {
	return filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return apperr.Io(err.Error())
		}
		if entry.IsDir() && entry.Name() == "__pycache__" {
			if removeErr := os.RemoveAll(path); removeErr != nil {
				slog.Warn(fmt.Sprintf("Failed to remove __pycache__ %s: %v", redact.PathName(path), removeErr))
			}
			return filepath.SkipDir
		}
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".pyc" {
			if removeErr := os.Remove(path); removeErr != nil {
				slog.Warn(fmt.Sprintf("Failed to remove .pyc file %s: %v", redact.PathName(path), removeErr))
			}
		}
		return nil
	})
}
