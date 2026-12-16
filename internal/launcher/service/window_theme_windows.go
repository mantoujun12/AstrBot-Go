//go:build windows

package service

import (
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

var (
	dwmapi               = syscall.NewLazyDLL("dwmapi.dll")
	procDwmSetWindowAttr = dwmapi.NewProc("DwmSetWindowAttribute")
)

func applyNativeWindowTheme(window application.Window, dark bool) error {
	hwnd := window.NativeWindow()
	if hwnd == nil {
		return nil
	}
	value := int32(0)
	if dark {
		value = 1
	}
	const dwmwaUseImmersiveDarkMode = 20
	_, _, _ = procDwmSetWindowAttr.Call(uintptr(hwnd), dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&value)), unsafe.Sizeof(value))
	return nil
}
