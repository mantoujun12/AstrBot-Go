// Package secrets stores launcher secrets (dashboard and proxy passwords)
// in the OS credential store under a fixed service name.
//
// Every operation is best-effort: a missing or broken credential store must
// never break sign-in or settings saves, so failures degrade to plaintext
// behavior instead of erroring out. Secret values are never logged.
package secrets

import (
	"fmt"
	"log/slog"
	"sync/atomic"
)

// ServiceName is the credential-store service name; it matches the
// identifier used by the previous Tauri builds so stored secrets survive
// the backend migration.
const ServiceName = "com.github.mantoujun12.astrbot-go"

// ProxyPasswordKey is the credential key for the HTTP proxy password.
const ProxyPasswordKey = "proxy_password"

// InstanceDashboardPasswordKey returns the credential key for one
// instance's dashboard password.
func InstanceDashboardPasswordKey(instanceID string) string {
	return fmt.Sprintf("instance/%s/dashboard_password", instanceID)
}

// Backend is a credential-store backend. Errors are plain diagnostics:
// they are only ever logged, never shown to the user, and never contain
// secrets.
type Backend interface {
	// Get returns the stored value; found is false when the entry does not
	// exist. An error means the backend itself failed (unavailable,
	// locked, permission denied, ...).
	Get(key string) (value string, found bool, err error)
	Set(key, value string) error
	// Delete must treat a missing entry as success.
	Delete(key string) error
}

// unavailableBackend is used when no platform backend registered itself;
// every operation reports the store as unusable so callers keep their
// plaintext fallback.
type unavailableBackend struct{}

func (unavailableBackend) Get(string) (string, bool, error) {
	return "", false, errUnavailable()
}

func (unavailableBackend) Set(string, string) error { return errUnavailable() }

func (unavailableBackend) Delete(string) error { return errUnavailable() }

func errUnavailable() error {
	return &unavailableError{}
}

type unavailableError struct{}

func (*unavailableError) Error() string {
	return "no OS credential store is available on this platform"
}

var (
	activeBackend atomic.Pointer[Backend]
	// unavailableWarned is set once the credential store has failed in
	// this process, so the plaintext fallback warning is logged once
	// instead of on every operation.
	unavailableWarned atomic.Bool
)

// RegisterBackend installs the platform credential-store backend. It is
// called from the platform backend's init and by tests that need a
// controlled store.
func RegisterBackend(backend Backend) {
	activeBackend.Store(&backend)
}

func current() Backend {
	if backend := activeBackend.Load(); backend != nil {
		return *backend
	}
	return unavailableBackend{}
}

func warnUnavailableOnce(err error) {
	if !unavailableWarned.Swap(true) {
		slog.Warn("OS keychain is unavailable (" + err.Error() + "); secrets fall back to plaintext config storage")
	}
}

// StoreSecret writes a secret to the credential store and verifies that a
// read-back returns the same value. Returns false when the store is unusable
// or the read-back does not match, in which case the caller must keep the
// plaintext fallback.
func StoreSecret(key, value string) bool {
	backend := current()
	if err := backend.Set(key, value); err != nil {
		warnUnavailableOnce(err)
		return false
	}
	stored, found, err := backend.Get(key)
	if err != nil {
		warnUnavailableOnce(err)
		return false
	}
	if !found || stored != value {
		slog.Warn("OS keychain read-back did not match for " + key + "; keeping the plaintext value")
		return false
	}
	return true
}

// GetSecret reads a secret from the credential store; "" means the entry
// is missing or the store is unusable, and callers then use the plaintext
// fallback field.
func GetSecret(key string) string {
	value, found, err := current().Get(key)
	if err != nil {
		warnUnavailableOnce(err)
		return ""
	}
	if !found {
		return ""
	}
	return value
}

// DeleteSecret removes a secret from the credential store. Best-effort:
// failures are logged once and otherwise ignored, so clearing a password
// or deleting an instance never fails because of the credential store.
func DeleteSecret(key string) {
	if err := current().Delete(key); err != nil {
		warnUnavailableOnce(err)
	}
}

// ResolveSecret returns the effective secret value. A non-empty plaintext
// field (legacy data or the no-keychain fallback) always wins; otherwise
// the credential store is the source of truth.
func ResolveSecret(key, plaintext string) string {
	if plaintext != "" {
		return plaintext
	}
	return GetSecret(key)
}

// HasSecret reports whether a usable secret exists, either as plaintext or
// in the credential store.
func HasSecret(key, plaintext string) bool {
	return plaintext != "" || GetSecret(key) != ""
}
