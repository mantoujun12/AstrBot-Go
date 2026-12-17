package network

import (
	"log/slog"
	"sync/atomic"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/net"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/proxy"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

// ProxySettings resolves the proxy for the app from the config record,
// with environment and system fallbacks.
func ProxySettings(cfg *config.AppConfig) (*proxy.Settings, error) {
	return proxy.ResolveProxyFromConfig(cfg)
}

// BuildHTTPClientFromConfig builds the API client for the resolved proxy.
func BuildHTTPClientFromConfig(cfg *config.AppConfig) (*net.Client, error) {
	settings, err := ProxySettings(cfg)
	if err != nil {
		return nil, err
	}
	return net.BuildHTTPClientWithProxy(settings)
}

// BuildRuntimeHTTPClientFromConfig builds the HTTPS-only runtime client used
// for component downloads.
func BuildRuntimeHTTPClientFromConfig(cfg *config.AppConfig) (*net.Client, error) {
	settings, err := ProxySettings(cfg)
	if err != nil {
		return nil, err
	}
	return net.BuildRuntimeHTTPClientWithProxy(settings)
}

// BuildDownloadClientFromConfig builds the download client for the
// resolved proxy. Downloads must not keep the 30 s total timeout used by
// API requests, otherwise long transfers (and paused ones) would be
// aborted.
func BuildDownloadClientFromConfig(cfg *config.AppConfig) (*net.Client, error) {
	settings, err := ProxySettings(cfg)
	if err != nil {
		return nil, err
	}
	return net.BuildDownloadClientWithProxy(settings)
}

// The shared API client mirrors the previous backend's AppState client:
// built once at startup from the config proxy (falling back to a default
// client) and replaced live whenever the proxy configuration is saved.
var sharedAPIClient atomic.Pointer[net.Client]

// APIClient returns the shared API client.
func APIClient() *net.Client {
	if client := sharedAPIClient.Load(); client != nil {
		return client
	}
	return defaultAPIClient()
}

// ReplaceAPIClient swaps the shared API client after a configuration
// change.
func ReplaceAPIClient(client *net.Client) {
	sharedAPIClient.Store(client)
}

// InitAPIClient builds the shared API client from the stored config,
// falling back to a default client when the proxy settings are broken so
// the app keeps working.
func InitAPIClient() {
	cfg, err := config.LoadConfig()
	if err != nil {
		slog.Warn("Failed to load config for the HTTP client, using the default client: " + err.Error())
		ReplaceAPIClient(defaultAPIClient())
		return
	}
	client, err := BuildHTTPClientFromConfig(&cfg)
	if err != nil {
		slog.Warn("Failed to initialize HTTP client with proxy settings, falling back to default client: " + redact.Text(err.Error()))
		ReplaceAPIClient(defaultAPIClient())
		return
	}
	ReplaceAPIClient(client)
}

// defaultAPIClient mirrors the previous backend's fallback: a plain
// no-proxy client.
func defaultAPIClient() *net.Client {
	client, err := net.BuildHTTPClientWithProxy(nil)
	if err != nil {
		// A client without a proxy cannot fail to build; keep the error
		// path honest anyway.
		slog.Error("Failed to create the fallback HTTP client: " + err.Error())
	}
	return client
}
