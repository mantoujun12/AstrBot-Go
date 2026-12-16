//go:build !windows

package secrets

// No platform credential store is registered on this platform yet. Every
// operation goes through the unavailable backend, which keeps secrets in
// their plaintext config fields exactly like the previous backend behaved
// when the OS keychain could not be used.
