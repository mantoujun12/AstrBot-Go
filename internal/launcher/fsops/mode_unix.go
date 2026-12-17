//go:build unix

package fsops

import "os"

func privateSiblingMode(dest string) (os.FileMode, error) {
	info, err := os.Stat(dest)
	if err == nil {
		return info.Mode().Perm() & 0o600, nil
	}
	if os.IsNotExist(err) {
		return 0o600, nil
	}
	return 0, err
}
