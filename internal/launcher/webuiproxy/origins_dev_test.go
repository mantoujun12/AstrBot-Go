//go:build !production

package webuiproxy

import (
	"slices"
	"testing"
)

func TestLauncherOriginsIncludeViteDevServerInDebugBuilds(t *testing.T) {
	if slices.Contains(LauncherOrigins, "http://localhost:1420") {
		return
	}
	t.Fatalf("debug origins missing Vite dev server: %v", LauncherOrigins)
}

func TestDevelopmentLauncherOriginsIncludeWailsDevProxy(t *testing.T) {
	t.Setenv("FRONTEND_DEVSERVER_URL", "http://localhost:5143")
	origins := developmentLauncherOrigins()
	if !slices.Contains(origins, "http://wails.localhost:5143") {
		t.Fatalf("debug origins missing Wails proxy: %v", origins)
	}
}
