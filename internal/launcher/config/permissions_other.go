//go:build !unix

package config

// restrictRecordPermissions is a no-op on Windows, which keeps the default
// per-user ACL for record files.
func restrictRecordPermissions(path string) error {
	return nil
}
