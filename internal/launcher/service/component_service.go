package service

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/component"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/download"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/net"
)

// ComponentService exposes runtime component management and update checks to
// the frontend.
type ComponentService struct{}

// ServiceStartup loads the component update cache at startup.
func (s *ComponentService) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	component.InitComponentUpdatesCache()
	return nil
}

func componentClient() (*net.Client, error) {
	cfg, err := config.LoadConfig()
	if err != nil {
		return component.RuntimeClient(nil)
	}
	return component.RuntimeClient(&cfg)
}

func emitDownloadProgress(progress download.Progress) {
	app := application.Get()
	if app == nil {
		return
	}
	app.Event.Emit("download-progress", progress)
}

func parseComponentID(componentID string) (component.ComponentID, error) {
	id, ok := component.ParseComponentID(componentID)
	if !ok {
		return "", apperr.Other("Unknown component: " + componentID)
	}
	return id, nil
}

// InstallComponent installs a runtime component if it is not present.
func (s *ComponentService) InstallComponent(componentID string) (component.ComponentActionResult, error) {
	id, err := parseComponentID(componentID)
	if err != nil {
		return component.ComponentActionResult{}, err
	}
	client, err := componentClient()
	if err != nil {
		return component.ComponentActionResult{}, err
	}
	return component.InstallComponent(context.Background(), client, id, emitDownloadProgress)
}

// ReinstallComponent redownloads and replaces a runtime component.
func (s *ComponentService) ReinstallComponent(componentID string) (component.ComponentActionResult, error) {
	id, err := parseComponentID(componentID)
	if err != nil {
		return component.ComponentActionResult{}, err
	}
	client, err := componentClient()
	if err != nil {
		return component.ComponentActionResult{}, err
	}
	return component.ReinstallComponent(context.Background(), client, id, emitDownloadProgress)
}

// UninstallComponent removes a runtime component.
func (s *ComponentService) UninstallComponent(componentID string) (component.ComponentActionResult, error) {
	id, err := parseComponentID(componentID)
	if err != nil {
		return component.ComponentActionResult{}, err
	}
	return component.UninstallComponent(id)
}

// CheckComponentUpdates checks the managed runtime components for updates.
func (s *ComponentService) CheckComponentUpdates(forceRefresh bool) (component.ComponentUpdateCheckResult, error) {
	return component.CheckComponentUpdates(context.Background(), forceRefresh)
}

// ClearUvCache clears the uv package cache.
func (s *ComponentService) ClearUvCache() error {
	return component.ClearUVCache(context.Background())
}
