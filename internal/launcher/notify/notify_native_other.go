//go:build !linux && !darwin

package notify

import "errors"

var errNativeNotificationUnavailable = errors.New("desktop notification service is unavailable")

func dispatchNative(string, string) error { return errNativeNotificationUnavailable }

// Shutdown is a no-op on platforms without the native notification service.
func Shutdown() {}
