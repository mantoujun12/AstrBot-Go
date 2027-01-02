package service

import "github.com/mantoujun12/AstrBot-Go/internal/launcher/proxy"

// resolveProxyPassword decides which password a proxy operation should use
// and whether SaveProxy should keep the stored password untouched. A blank
// submitted password reuses the stored one only when the normalized proxy
// endpoint (URL, port, username) matches, so credentials are never sent to
// or persisted under a different proxy.
func resolveProxyPassword(candidate, stored proxy.Fields, storedPassword string, clearProxyPassword bool) (effectivePassword string, preservePassword bool) {
	if clearProxyPassword {
		return "", false
	}
	if candidate.Password != "" {
		return candidate.Password, false
	}
	sameEndpoint := candidate.URL == stored.URL && candidate.Port == stored.Port && candidate.Username == stored.Username
	if !sameEndpoint {
		return "", false
	}
	return storedPassword, true
}
