package config

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/fsops"
)

// recordPathError redacts a record path down to its file name so
// diagnostics never expose the user's directory layout.
func recordPathError(path string) string {
	name := filepath.Base(path)
	if name == "" || name == "." || name == string(filepath.Separator) {
		return "<unknown>"
	}
	return name
}

// readJSONText reads a JSON record file, returning ok=false when the file
// does not exist.
func readJSONText(path string) (string, bool, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("read %s: %w", recordPathError(path), err)
	}
	return string(content), true, nil
}

// writeJSONAtomic serializes a record as pretty JSON and publishes it
// atomically (unique sibling temp file + rename). On Unix the temp file is
// created with owner-only access from the start, preserving the owner bits
// of an existing record, because records may still hold plaintext secrets.
func writeJSONAtomic(path string, value any) error {
	if err := ensureDataDirs(); err != nil {
		return err
	}
	payload, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("serialize %s: %w", recordPathError(path), err)
	}
	temp, file, err := fsops.CreatePrivateSiblingFile(path, "tmp")
	if err != nil {
		return fmt.Errorf("write %s: %w", recordPathError(path), err)
	}
	published := false
	defer func() {
		_ = file.Close()
		if !published {
			_ = os.Remove(temp)
		}
	}()
	if _, err := file.Write(payload); err != nil {
		return fmt.Errorf("write %s: %w", recordPathError(path), err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("write %s: %w", recordPathError(path), err)
	}
	if err := os.Rename(temp, path); err != nil {
		return fmt.Errorf("rename %s: %w", recordPathError(path), err)
	}
	published = true
	return nil
}

// persistScrubbedRecord persists a record whose secrets were just
// scrubbed. A write failure must not break loading: the secrets are already
// safe in the credential store, the plaintext stays on disk, and the
// migration retries on the next load.
func persistScrubbedRecord(path string, value any) {
	if err := writeJSONAtomic(path, value); err != nil {
		slog.Warn("Failed to persist the scrubbed record " + recordPathError(path) + ": " + err.Error())
	}
}
