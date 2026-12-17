//go:build !windows

package i18n

import (
	"os"
	"strings"
)

// detect reads the process locale environment, mirroring how the previous
// backend's OS locale detection behaved on Unix-like systems.
func detect() Locale {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			return localeFromTag(strings.SplitN(value, ".", 2)[0])
		}
	}
	return defaultLocale
}
