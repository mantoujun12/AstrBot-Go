//go:build !windows && !linux

package secrets

// On macOS and other non-Windows/non-Linux platforms no native credential
// store is registered yet. Every operation goes through the unavailable
// backend, which keeps secrets in their plaintext config fields and logs the
// fallback once, matching the previous backend's behaviour when no keychain
// was usable.
