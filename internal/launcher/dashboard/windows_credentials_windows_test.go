//go:build windows

package dashboard

import (
	"errors"
	"testing"
	"time"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
)

func TestWindowsLoopbackCredentialPostDeniesMissingManagedPeer(t *testing.T) {
	endpoint := instanceEndpoint{host: "127.0.0.1", port: 6185}
	status, content, handled, err := (*credentialPeer)(nil).postCredential(
		endpoint,
		"/api/auth/login",
		nil,
		map[string]string{"username": "admin", "password": "secret"},
		time.Second,
	)
	if !handled {
		t.Fatal("loopback credential post was not handled on Windows")
	}
	if status != 0 || len(content) != 0 {
		t.Fatalf("status=%d content=%d, want empty", status, len(content))
	}
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code() != apperr.CodeInstanceNotRunning {
		t.Fatalf("err = %v, want InstanceNotRunning", err)
	}
}

func TestWindowsNonLoopbackCredentialPostUsesExistingClient(t *testing.T) {
	endpoint := instanceEndpoint{host: "192.168.1.2", port: 6185}
	_, _, handled, err := (*credentialPeer)(nil).postCredential(
		endpoint,
		"/api/auth/login",
		nil,
		map[string]string{},
		time.Second,
	)
	if handled || err != nil {
		t.Fatalf("handled=%v err=%v, want unhandled nil", handled, err)
	}
}
