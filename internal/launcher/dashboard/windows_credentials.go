package dashboard

import (
	"errors"
	"net/netip"
	"strings"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
)

// credentialPeer ties a dashboard endpoint to the managed instance whose
// process tree may receive automatic sign-in credentials.
type credentialPeer struct {
	manager    *process.ProcessManager
	instanceID string
}

func newCredentialPeer(manager *process.ProcessManager, instanceID string) *credentialPeer {
	if manager == nil || strings.TrimSpace(instanceID) == "" {
		return nil
	}
	return &credentialPeer{manager: manager, instanceID: instanceID}
}

func loopbackCredentialAddr(host string) (netip.Addr, bool) {
	value := strings.Trim(strings.TrimSpace(host), "[]")
	addr, err := netip.ParseAddr(value)
	if err != nil || addr.Zone() != "" || !addr.IsLoopback() {
		return netip.Addr{}, false
	}
	return addr, true
}

// shouldFallbackAfterDesktopExchange reports whether a failed desktop-session
// exchange may fall back to stored dashboard credentials. A peer-verification
// denial must be surfaced instead of falling back.
func shouldFallbackAfterDesktopExchange(err error) bool {
	var appErr *apperr.Error
	if errors.As(err, &appErr) && appErr.Code() == apperr.CodeInstanceNotRunning {
		return false
	}
	return true
}
