//go:build !windows

package lockcheck

func collectFilesForLockCheck(string) ([]string, error) {
	return []string{}, nil
}

func ensureTargetNotLocked([]string) error {
	return nil
}
