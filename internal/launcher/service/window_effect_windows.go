package service

import (
	"fmt"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

func nativeWindowEffects() []WindowEffect {
	// DWMWA_SYSTEMBACKDROP_TYPE is documented starting with Windows 11 22H2.
	if !w32.SupportsBackdropTypes() {
		return nil
	}
	return []WindowEffect{WindowEffectMica, WindowEffectMicaAlt, WindowEffectAcrylic}
}

func configureMainWindowEffect(options *application.WebviewWindowOptions) {
	if len(nativeWindowEffects()) != 0 {
		// Prepare WebView2 composition without Wails selecting a backdrop.
		// The frontend remains opaque until DWM successfully applies one.
		options.BackgroundType = application.BackgroundTypeTransparent
	}
}

func applyNativeWindowEffect(window application.Window, effect WindowEffect) error {
	hwnd := window.NativeWindow()
	if hwnd == nil {
		return fmt.Errorf("missing HWND")
	}
	backdrop := application.None
	switch effect {
	case WindowEffectMica:
		backdrop = application.Mica
	case WindowEffectMicaAlt:
		backdrop = application.Tabbed
	case WindowEffectAcrylic:
		backdrop = application.Acrylic
	}
	// An explicit backdrop paints the entire window. Keep Wails' frame
	// margins intact so its custom caption buttons retain Snap Layouts.
	const dwmwaSystemBackdropType = 38
	result, _, _ := procDwmSetWindowAttr.Call(
		uintptr(hwnd), dwmwaSystemBackdropType, uintptr(unsafe.Pointer(&backdrop)), unsafe.Sizeof(backdrop),
	)
	if int32(result) < 0 {
		return fmt.Errorf("DwmSetWindowAttribute failed with HRESULT 0x%08X", uint32(result))
	}
	return nil
}
