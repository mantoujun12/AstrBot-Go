//go:build !windows

package proxy

// sysproxyRead reports no system proxy on this platform, matching the
// previous backend, which only read the Windows (IE settings) and macOS
// system proxies and fell back elsewhere.
func sysproxyRead() *Settings {
	return nil
}
