//go:build !windows && !linux && (!darwin || ios)

package secrets

// On platforms without a native credential-store backend every operation goes
// through the unavailable backend, which keeps secrets in their plaintext
// config fields and logs the fallback once.
