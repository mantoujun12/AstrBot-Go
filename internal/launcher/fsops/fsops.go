// Package fsops provides the safe file replacement used by caches and
// downloaded artifacts.
package fsops

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
)

// UniqueSiblingPath returns a fresh sibling path for a temporary file,
// derived from the destination's name and a random tag.
func UniqueSiblingPath(path, tag string) (string, error) {
	parent := filepath.Dir(path)
	if parent == "" {
		return "", fmt.Errorf("path %s has no parent directory", path)
	}
	random := make([]byte, 8)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("generate temp name: %w", err)
	}
	name := "." + filepath.Base(path) + "." + tag + "-" + hex.EncodeToString(random)
	return filepath.Join(parent, name), nil
}

// CreateUniqueSiblingFile creates a new sibling file with tag, retrying if a
// random name collides.
func CreateUniqueSiblingFile(path, tag string) (string, *os.File, error) {
	return createUniqueSiblingFile(path, tag, 0o666)
}

// CreatePrivateSiblingFile creates a new unique sibling file for a
// replacement. On Unix the file is created owner-only from the start,
// preserving the owner bits of an existing destination (mode & 0o600) or
// using 0o600 for a new destination; other platforms keep the default
// creation mode.
func CreatePrivateSiblingFile(path, tag string) (string, *os.File, error) {
	mode, err := privateSiblingMode(path)
	if err != nil {
		return "", nil, err
	}
	return createUniqueSiblingFile(path, tag, mode)
}

func createUniqueSiblingFile(path, tag string, mode os.FileMode) (string, *os.File, error) {
	for range 8 {
		candidate, err := UniqueSiblingPath(path, tag)
		if err != nil {
			return "", nil, err
		}
		file, err := os.OpenFile(candidate, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if err == nil {
			return candidate, file, nil
		}
		if os.IsExist(err) {
			continue
		}
		return "", nil, fmt.Errorf("create temporary file: %w", err)
	}
	return "", nil, fmt.Errorf("failed to create a unique temporary file after repeated attempts")
}

// ReplaceFileAtomically publishes temp over dest. When dest exists it is
// first moved aside so a failed replacement can restore the previous file.
func ReplaceFileAtomically(temp, dest string) error {
	if _, err := os.Stat(dest); err != nil {
		if os.IsNotExist(err) {
			return os.Rename(temp, dest)
		}
		return err
	}

	backup, err := UniqueSiblingPath(dest, "bak")
	if err != nil {
		return err
	}
	if err := os.Rename(dest, backup); err != nil {
		return fmt.Errorf("preserve the existing file: %w", err)
	}

	switch renameErr := os.Rename(temp, dest); renameErr {
	case nil:
		if err := os.Remove(backup); err != nil {
			// The replacement succeeded; only the backup cleanup failed.
			slog.Warn("Replaced " + filepath.Base(dest) + " but failed to remove its temporary backup: " + err.Error())
		}
		return nil
	default:
		if restoreErr := os.Rename(backup, dest); restoreErr != nil {
			return fmt.Errorf("replace failed (%v) and restoring the previous file also failed (%v); the previous file is kept as %s", renameErr, restoreErr, filepath.Base(backup))
		}
		return fmt.Errorf("replace the existing file; the previous file was restored: %w", renameErr)
	}
}
