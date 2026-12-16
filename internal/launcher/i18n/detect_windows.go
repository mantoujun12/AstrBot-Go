//go:build windows

package i18n

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// detect reads the user's UI locale from Windows.
func detect() Locale {
	modkernel32 := windows.NewLazySystemDLL("kernel32.dll")
	procGetUserDefaultLocaleName := modkernel32.NewProc("GetUserDefaultLocaleName")

	buffer := make([]uint16, 85) // LOCALE_NAME_MAX_LENGTH
	ret, _, _ := procGetUserDefaultLocaleName.Call(
		uintptr(unsafe.Pointer(&buffer[0])),
		uintptr(len(buffer)),
	)
	if ret == 0 {
		return defaultLocale
	}
	return localeFromTag(strings.ToLower(windows.UTF16ToString(buffer)))
}
