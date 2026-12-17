//go:build production

package webuiproxy

// LauncherOrigins are the parent origins allowed to send session messages.
// Production builds only trust shipped launcher origins.
var LauncherOrigins = []string{
	"wails://wails",
	"http://wails.localhost",
	"https://wails.localhost",
}
