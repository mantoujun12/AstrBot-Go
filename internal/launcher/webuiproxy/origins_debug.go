//go:build !production

package webuiproxy

// LauncherOrigins are the parent origins allowed to send session messages.
// Debug builds also trust the Vite dev server.
var LauncherOrigins = []string{
	"wails://wails",
	"http://wails.localhost",
	"https://wails.localhost",
	"http://localhost:1420",
}
