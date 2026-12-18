//go:build !windows && (!darwin || ios || server || purego || !cgo || !private_mac_apis)

package service

import "github.com/wailsapp/wails/v3/pkg/application"

func nativeWindowEffects() []WindowEffect { return nil }

func configureMainWindowEffect(*application.WebviewWindowOptions) {}

func applyNativeWindowEffect(application.Window, WindowEffect) error { return nil }
