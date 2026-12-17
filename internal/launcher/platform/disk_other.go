//go:build !windows && !linux && !darwin

package platform

import "errors"

// AvailableDiskBytes reports unsupported on platforms without a probe.
func AvailableDiskBytes(string) (uint64, error) {
	return 0, errors.New("disk space checks are unsupported on this platform")
}
