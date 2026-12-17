//go:build !production

package webuiproxy

import "testing"

func TestLauncherOriginsIncludeViteDevServerInDebugBuilds(t *testing.T) {
	for _, origin := range LauncherOrigins {
		if origin == "http://localhost:1420" {
			return
		}
	}
	t.Fatalf("debug origins missing Vite dev server: %v", LauncherOrigins)
}
