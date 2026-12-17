//go:build darwin && !ios && !server && !purego && cgo

package service

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa

#import <Cocoa/Cocoa.h>

static void applyWindowAppearance(void* handle, int dark) {
    NSWindow* window = (NSWindow*)handle;
    if (window == nil) {
        return;
    }
    NSString* name = dark ? NSAppearanceNameDarkAqua : NSAppearanceNameAqua;
    NSAppearance* appearance = [NSAppearance appearanceNamed:name];
    [window setAppearance:appearance];
}
*/
import "C"

import (
	"github.com/wailsapp/wails/v3/pkg/application"
)

func applyNativeWindowTheme(window application.Window, dark bool) error {
	handle := window.NativeWindow()
	if handle == nil {
		return nil
	}
	flag := C.int(0)
	if dark {
		flag = 1
	}
	application.InvokeSync(func() {
		C.applyWindowAppearance(handle, flag)
	})
	return nil
}
