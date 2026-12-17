//go:build !production

package webuiproxy

import (
	"net/url"
	"os"
	"strings"
)

// LauncherOrigins are the parent origins allowed to send session messages.
// Debug builds also trust the Vite dev server and Wails's proxied origin.
var LauncherOrigins = developmentLauncherOrigins()

func developmentLauncherOrigins() []string {
	origins := []string{
		"wails://wails",
		"http://wails.localhost",
		"https://wails.localhost",
		"http://localhost:1420",
	}
	raw := strings.TrimSpace(os.Getenv("FRONTEND_DEVSERVER_URL"))
	parsed, err := url.Parse(raw)
	if err != nil || parsed.User != nil || parsed.Hostname() != "localhost" || parsed.Port() == "" ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") {
		return origins
	}
	proxiedOrigin := parsed.Scheme + "://wails.localhost:" + parsed.Port()
	for _, origin := range origins {
		if origin == proxiedOrigin {
			return origins
		}
	}
	return append(origins, proxiedOrigin)
}
