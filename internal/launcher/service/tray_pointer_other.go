//go:build !windows

package service

import "github.com/wailsapp/wails/v3/pkg/application"

func currentTrayAnchor() (*application.Point, *application.Rect) {
	return nil, nil
}
