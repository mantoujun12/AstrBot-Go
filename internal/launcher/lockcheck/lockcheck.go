// Package lockcheck verifies that target files are not held open by another
// process before offline instance data is modified.
package lockcheck

// CollectFilesForLockCheck walks a directory and collects files to register
// with the platform lock checker.
func CollectFilesForLockCheck(dir string) ([]string, error) {
	return collectFilesForLockCheck(dir)
}

// EnsureTargetNotLocked returns a structured ProcessLocking error when any
// target file is held open by another process.
func EnsureTargetNotLocked(targetFiles []string) error {
	return ensureTargetNotLocked(targetFiles)
}
