package dashboard

import (
	"testing"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
)

func TestShouldFallbackAfterDesktopExchangeRejectsPeerDenial(t *testing.T) {
	if shouldFallbackAfterDesktopExchange(apperr.InstanceNotRunning()) {
		t.Fatal("peer verification denial must not fall back to stored credentials")
	}
	if !shouldFallbackAfterDesktopExchange(networkError("Dashboard stream failed")) {
		t.Fatal("protocol failure should allow stored credential fallback")
	}
	if !shouldFallbackAfterDesktopExchange(apperr.Process("boom")) {
		t.Fatal("unrelated failure should allow stored credential fallback")
	}
}

func TestLoopbackCredentialAddr(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "127.0.0.2", "::1", "[::1]", "[127.0.0.1]"} {
		addr, ok := loopbackCredentialAddr(host)
		if !ok || !addr.IsLoopback() {
			t.Errorf("loopback host %q rejected: addr=%v ok=%v", host, addr, ok)
		}
	}
	for _, host := range []string{"", "localhost", "0.0.0.0", "192.168.1.2", "example.com", "::1%lo", "[::1]x"} {
		if addr, ok := loopbackCredentialAddr(host); ok {
			t.Errorf("non-loopback host %q accepted as %v", host, addr)
		}
	}
}
