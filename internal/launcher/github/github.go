// Package github fetches and caches GitHub release listings.
//
// Release lists carry a sizeable JSON payload and are needed on every
// startup, so they are cached in memory and on disk with an 8-hour TTL; a
// failed refresh falls back to the stale cache instead of emptying the
// version list.
package github

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"sync/atomic"
	"time"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/fsops"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/net"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/network"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

// releasesCacheTTL bounds how long a fetched release list stays fresh.
const releasesCacheTTL = 8 * time.Hour

var (
	sharedCache atomic.Pointer[releasesCache]
	// fetchRemote is the seam for tests; production fetches through the
	// supplied client.
	fetchRemote = fetchReleasesRemote
	// loadConfig is the seam for the config store; production loads the
	// real record.
	loadConfig = config.LoadConfig
)

// releasesCache is the on-disk and in-memory cache shape.
type releasesCache struct {
	Releases    []network.GitHubRelease `json:"releases"`
	FetchedAtMs uint64                  `json:"fetched_at_ms"`
}

func nowMs() uint64 {
	return uint64(time.Now().UnixMilli())
}

func isCacheExpired(fetchedAtMs uint64) bool {
	return time.Since(time.UnixMilli(int64(fetchedAtMs))) >= releasesCacheTTL
}

// versionListPath is the cache file location seam; production resolves it
// from the data directory.
var versionListPath = func() (string, error) {
	return paths.VersionListCachePath()
}

// ensureCacheDir makes sure the cache directory exists.
func ensureCacheDir() error {
	return paths.EnsureDataDirs()
}

// loadReleasesCacheFromDisk reads the cache file, tolerating a missing or
// corrupted copy.
func loadReleasesCacheFromDisk() *releasesCache {
	path, err := versionListPath()
	if err != nil {
		return nil
	}
	content, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			slog.Warn("Failed to read releases cache from " + redact.PathName(path) + ": " + err.Error())
		}
		return nil
	}

	var cache releasesCache
	if err := json.Unmarshal(content, &cache); err != nil {
		slog.Warn("Failed to parse releases cache from " + redact.PathName(path) + ": " + err.Error())
		return nil
	}
	return &cache
}

// saveReleasesCacheToDisk publishes the cache atomically; failures are
// logged and otherwise ignored so a read-only disk never breaks fetching.
func saveReleasesCacheToDisk(cache *releasesCache) {
	if err := ensureCacheDir(); err != nil {
		slog.Warn("Failed to ensure data dirs before saving releases cache: " + err.Error())
		return
	}

	path, err := versionListPath()
	if err != nil {
		slog.Warn("Failed to resolve the releases cache path: " + err.Error())
		return
	}
	temp, err := fsops.UniqueSiblingPath(path, "tmp")
	if err != nil {
		slog.Warn("Failed to prepare temp file for releases cache: " + err.Error())
		return
	}

	payload, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		slog.Warn("Failed to serialize releases cache: " + err.Error())
		return
	}
	if err := os.WriteFile(temp, payload, 0o666); err != nil {
		_ = os.Remove(temp)
		slog.Warn("Failed to write releases cache to " + redact.PathName(path) + ": " + err.Error())
		return
	}
	if err := fsops.ReplaceFileAtomically(temp, path); err != nil {
		_ = os.Remove(temp)
		slog.Warn("Failed to publish releases cache to " + redact.PathName(path) + ": " + err.Error())
	}
}

// fetchReleasesRemote loads the release list from the configured GitHub
// (proxy) URL.
func fetchReleasesRemote(ctx context.Context, client *net.Client) ([]network.GitHubRelease, error) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, err
	}
	url := network.AstrbotReleasesAPIURL(&cfg)
	return net.FetchJSON[[]network.GitHubRelease](ctx, client, url)
}

// InitReleasesCache loads the disk cache into memory at startup.
func InitReleasesCache() {
	sharedCache.Store(loadReleasesCacheFromDisk())
}

// FetchReleases returns the AstrBot release list, refreshing the cache
// when it is missing or expired. A failed refresh falls back to the stale
// cache so the version list keeps working offline.
func FetchReleases(ctx context.Context, client *net.Client, forceRefresh bool) ([]network.GitHubRelease, error) {
	cached := sharedCache.Load()

	if !forceRefresh && cached != nil && !isCacheExpired(cached.FetchedAtMs) {
		slog.Debug(fmt.Sprintf("Using cached releases (age: %dms)", nowMs()-cached.FetchedAtMs))
		return cached.Releases, nil
	}

	releases, err := fetchRemote(ctx, client)
	if err == nil {
		slog.Debug(fmt.Sprintf("Fetched %d releases from GitHub", len(releases)))
		fresh := &releasesCache{Releases: releases, FetchedAtMs: nowMs()}
		sharedCache.Store(fresh)
		saveReleasesCacheToDisk(fresh)
		return releases, nil
	}

	if cached != nil {
		slog.Warn("Failed to refresh releases, fallback to stale cache: " + redact.Text(err.Error()))
		return cached.Releases, nil
	}
	return nil, err
}

// FetchPythonReleases fetches python-build-standalone releases with full
// asset information.
func FetchPythonReleases(ctx context.Context, client *net.Client) ([]network.GitHubRelease, error) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, err
	}
	url := network.WrapWithProxy(cfg.GitHubProxy, network.PythonReleasesAPI)
	return net.FetchJSON[[]network.GitHubRelease](ctx, client, url)
}

// GetSourceArchiveURLs returns the source archive download chain for a
// tag. The configured GitHub proxy is silently dropped when the config
// cannot be read; at least make the fallback visible.
func GetSourceArchiveURLs(tag string) []string {
	cfg, err := loadConfig()
	if err != nil {
		slog.Warn("Falling back to the direct GitHub archive URL because the config could not be read: " + redact.Text(err.Error()))
		return []string{network.BuildDownloadURL(tag)}
	}
	return network.AstrbotSourceArchiveURLs(&cfg, tag)
}
