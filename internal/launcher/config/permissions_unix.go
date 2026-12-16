//go:build unix

package config

import "os"

// restrictRecordPermissions keeps a record readable by its owner only.
func restrictRecordPermissions(path string) error {
	return os.Chmod(path, 0o600)
}
