// Package desktop holds launcher-owned secrets used for desktop-managed
// WebUI session exchange.
package desktop

import (
	"crypto/rand"
	"encoding/hex"
	"sync"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
)

// Environment variables and endpoints for the desktop-managed WebUI session.
const (
	DesktopManagedEnv       = "ASTRBOT_DESKTOP_MANAGED"
	DesktopSessionSecretEnv = "ASTRBOT_DESKTOP_SESSION_SECRET"
	DesktopSessionHeader    = "X-AstrBot-Desktop-Session"
	DesktopSessionEndpoint  = "/api/v1/auth/desktop-session"
)

var (
	secretMu sync.Mutex
	secrets  = map[string]string{}
)

func generateSecret() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", apperr.Other("Failed to generate session secret: " + err.Error())
	}
	return hex.EncodeToString(bytes), nil
}

// Stored returns the stored secret for an instance when launched in this run.
func Stored(instanceID string) (string, bool) {
	secretMu.Lock()
	defer secretMu.Unlock()
	secret, ok := secrets[instanceID]
	return secret, ok
}

// SecretForLaunch returns the per-instance session secret, generating and
// caching a fresh 64-hex-character value when absent.
func SecretForLaunch(instanceID string) (string, error) {
	secretMu.Lock()
	if secret, ok := secrets[instanceID]; ok {
		secretMu.Unlock()
		return secret, nil
	}
	secretMu.Unlock()
	secret, err := generateSecret()
	if err != nil {
		return "", err
	}
	secretMu.Lock()
	if existing, ok := secrets[instanceID]; ok {
		secretMu.Unlock()
		return existing, nil
	}
	secrets[instanceID] = secret
	secretMu.Unlock()
	return secret, nil
}

// Remove drops the secret of a deleted instance.
func Remove(instanceID string) {
	secretMu.Lock()
	delete(secrets, instanceID)
	secretMu.Unlock()
}
