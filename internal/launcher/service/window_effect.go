package service

import (
	"context"
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
)

type WindowEffect string

const (
	WindowEffectSolid    WindowEffect = "solid"
	WindowEffectMica     WindowEffect = "mica"
	WindowEffectMicaAlt  WindowEffect = "micaAlt"
	WindowEffectAcrylic  WindowEffect = "acrylic"
	WindowEffectVibrancy WindowEffect = "vibrancy"
)

// AvailableWindowEffects reports the materials supported by this desktop build.
func (s *WindowService) AvailableWindowEffects() []WindowEffect {
	return append([]WindowEffect{WindowEffectSolid}, nativeWindowEffects()...)
}

// SetWindowEffect applies the requested material to the launcher window.
func (s *WindowService) SetWindowEffect(ctx context.Context, effect WindowEffect) error {
	if effect == WindowEffectSolid && len(nativeWindowEffects()) == 0 {
		return nil
	}
	for _, supported := range s.AvailableWindowEffects() {
		if effect != supported {
			continue
		}
		window, ok := ctx.Value(application.WindowKey).(application.Window)
		if !ok || window.Name() != mainWindowName {
			return apperr.Other("Launcher window is not available")
		}
		if err := applyNativeWindowEffect(window, effect); err != nil {
			slog.Warn("Failed to set launcher window effect", "effect", effect, "error", err)
			return apperr.Other("Failed to apply the window effect")
		}
		return nil
	}
	return apperr.Other("Unsupported window effect")
}
