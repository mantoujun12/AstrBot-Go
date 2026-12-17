//go:build production

package webuiproxy

import "testing"

func TestLauncherOriginsExcludeViteDevServerInProductionBuilds(t *testing.T) {
	foundWails := false
	for _, origin := range LauncherOrigins {
		if origin == "http://localhost:1420" {
			t.Fatalf("production origins must not trust Vite dev server: %v", LauncherOrigins)
		}
		if origin == "wails://wails" {
			foundWails = true
		}
	}
	if !foundWails {
		t.Fatalf("production origins missing Wails origin: %v", LauncherOrigins)
	}
}
