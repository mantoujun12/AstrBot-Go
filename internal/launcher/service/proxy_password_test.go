package service

import (
	"testing"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/proxy"
)

func TestResolveProxyPassword(t *testing.T) {
	stored := proxy.NewFields("http://old-proxy.local", "7890", "alice", "")

	tests := []struct {
		name           string
		candidate      proxy.Fields
		storedPassword string
		clear          bool
		wantPassword   string
		wantPreserve   bool
	}{
		{
			name:           "blank password same endpoint reuses stored",
			candidate:      proxy.NewFields(" http://old-proxy.local ", " 7890 ", " alice ", ""),
			storedPassword: "secret",
			wantPassword:   "secret",
			wantPreserve:   true,
		},
		{
			name:           "blank password changed url does not reuse or preserve",
			candidate:      proxy.NewFields("http://new-proxy.local", "7890", "alice", ""),
			storedPassword: "secret",
			wantPassword:   "",
			wantPreserve:   false,
		},
		{
			name:           "blank password changed port does not reuse or preserve",
			candidate:      proxy.NewFields("http://old-proxy.local", "7891", "alice", ""),
			storedPassword: "secret",
			wantPassword:   "",
			wantPreserve:   false,
		},
		{
			name:           "blank password changed username does not reuse or preserve",
			candidate:      proxy.NewFields("http://old-proxy.local", "7890", "bob", ""),
			storedPassword: "secret",
			wantPassword:   "",
			wantPreserve:   false,
		},
		{
			name:           "blank password cleared proxy does not reuse",
			candidate:      proxy.NewFields("", "", "", ""),
			storedPassword: "secret",
			wantPassword:   "",
			wantPreserve:   false,
		},
		{
			name:           "non-empty password is used even on same endpoint",
			candidate:      proxy.NewFields("http://old-proxy.local", "7890", "alice", "new-secret"),
			storedPassword: "secret",
			wantPassword:   "new-secret",
			wantPreserve:   false,
		},
		{
			name:           "non-empty password is used on changed endpoint",
			candidate:      proxy.NewFields("http://new-proxy.local", "7890", "alice", "new-secret"),
			storedPassword: "secret",
			wantPassword:   "new-secret",
			wantPreserve:   false,
		},
		{
			name:           "clearProxyPassword clears even with submitted password",
			candidate:      proxy.NewFields("http://old-proxy.local", "7890", "alice", "new-secret"),
			storedPassword: "secret",
			clear:          true,
			wantPassword:   "",
			wantPreserve:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotPassword, gotPreserve := resolveProxyPassword(tt.candidate, stored, tt.storedPassword, tt.clear)
			if gotPassword != tt.wantPassword || gotPreserve != tt.wantPreserve {
				t.Fatalf("resolveProxyPassword() = (%q, %v), want (%q, %v)", gotPassword, gotPreserve, tt.wantPassword, tt.wantPreserve)
			}
		})
	}
}
