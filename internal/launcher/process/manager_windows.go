//go:build windows

package process

import (
	"net"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/platform"
)

// OwnsDashboardConnection reports whether the connected loopback socket
// belongs to a live instance process that is a member of the instance's Job
// Object. Runtime liveness and PID recovery are not authorization checks.
func (m *ProcessManager) OwnsDashboardConnection(instanceID string, client, server net.Addr) bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.slots[instanceID]
	if !ok || entry.kind != slotLive || !entry.dashboardEnabled || entry.ownership == nil || entry.launchExited == nil {
		return false
	}
	serverEndpoint, ok := connectionEndpointFromAddr(server)
	if !ok || entry.port == 0 || entry.port != serverEndpoint.port {
		return false
	}
	if entry.launchExited.Load() {
		return false
	}
	job, ok := entry.ownership.(*platform.InstanceJob)
	if !ok || job == nil {
		return false
	}
	verified := ownsConnection(job, client, server)
	return verified && !entry.launchExited.Load()
}
