//go:build !windows

package service

import "github.com/wailsapp/wails/v3/pkg/application"

func applyNativeWindowTheme(application.Window, bool) error { return nil }
