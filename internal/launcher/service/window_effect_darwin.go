//go:build darwin && !ios && !server && !purego && cgo && private_mac_apis

package service

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa

#include <stdbool.h>
#import <Cocoa/Cocoa.h>

static bool setLauncherVibrancy(void *handle, bool enabled) {
    NSWindow *window = (NSWindow *)handle;
    NSView *content = window.contentView;
    if (content == nil) {
        return false;
    }

    NSString *identifier = @"AstrBotLauncherWindowEffect";
    for (NSView *view in content.subviews) {
        if ([view.identifier isEqualToString:identifier]) {
            if (!enabled) {
                [view removeFromSuperview];
            }
            return true;
        }
    }

    if (enabled) {
        NSVisualEffectView *view = [[NSVisualEffectView alloc] initWithFrame:content.bounds];
        view.identifier = identifier;
        view.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
        view.material = NSVisualEffectMaterialWindowBackground;
        view.blendingMode = NSVisualEffectBlendingModeBehindWindow;
        [content addSubview:view positioned:NSWindowBelow relativeTo:nil];
        [view release];
    }
    return true;
}
*/
import "C"

import (
	"fmt"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func nativeWindowEffects() []WindowEffect {
	return []WindowEffect{WindowEffectVibrancy}
}

func configureMainWindowEffect(options *application.WebviewWindowOptions) {
	// Wails requires private_mac_apis to make its WKWebView transparent.
	options.Mac.Backdrop = application.MacBackdropTransparent
}

func applyNativeWindowEffect(window application.Window, effect WindowEffect) error {
	var applied bool
	application.InvokeSync(func() {
		applied = bool(C.setLauncherVibrancy(window.NativeWindow(), C.bool(effect == WindowEffectVibrancy)))
	})
	if !applied {
		return fmt.Errorf("missing NSWindow content view")
	}
	return nil
}
