package service

import (
	"context"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/updater"
)

// UpdaterService exposes launcher update operations to the frontend.
type UpdaterService struct {
	updater *updater.Service
}

func NewUpdaterService() *UpdaterService {
	return &UpdaterService{updater: updater.NewService()}
}

func (s *UpdaterService) CheckLauncherUpdate() (updater.Info, error) {
	return s.updater.Check(context.Background())
}

func (s *UpdaterService) DownloadLauncherUpdate() (updater.Info, error) {
	return s.updater.Download(context.Background())
}

func (s *UpdaterService) InstallLauncherUpdate() error {
	return s.updater.Install()
}
