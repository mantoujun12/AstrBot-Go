//go:build !windows && !linux && !darwin

package instance

import "errors"

func availableDiskBytes(string) (uint64, error) {
	return 0, errors.New("disk space checks are unsupported on this platform")
}
