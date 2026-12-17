//go:build windows

package service

import (
	"fmt"
	"log/slog"
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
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
	result, _, _ := procDwmSetWindowAttr.Call(
		uintptr(hwnd),
		dwmwaUseImmersiveDarkMode,
		uintptr(unsafe.Pointer(&value)),
		unsafe.Sizeof(value),
	)
	if int32(result) < 0 {
		err := fmt.Errorf("DwmSetWindowAttribute failed with HRESULT 0x%08X", uint32(result))
		slog.Warn("Failed to apply the immersive dark mode to the window title bar: " + err.Error())
		return apperr.Other(err.Error())
	}
	return nil
}
