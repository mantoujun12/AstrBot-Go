package service

import (
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/instance"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
)

// InstanceService exposes instance record and lifecycle operations to the
// frontend.
type InstanceService struct {
	process *process.ProcessManager
}

// NewInstanceService creates the instance service backed by the shared
// process manager.
func NewInstanceService(manager *process.ProcessManager) *InstanceService {
	return &InstanceService{process: manager}
}

// CreateInstance registers a new instance record and creates its directory.
func (s *InstanceService) CreateInstance(name, version string, port uint16) error {
	return instance.CreateInstance(name, version, port)
}

// RebuildInstanceManifest rescans the data directory and rewrites the
// version and instance records. It refuses to run while instances are
// active.
func (s *InstanceService) RebuildInstanceManifest() (instance.RebuildInstanceManifestResult, error) {
	if s.process != nil && len(s.process.ActiveIDs()) != 0 {
		return instance.RebuildInstanceManifestResult{}, apperr.InstanceRunning()
	}
	return instance.RebuildInstanceManifestFromDisk()
}
