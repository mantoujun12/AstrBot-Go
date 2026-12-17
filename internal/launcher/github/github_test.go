package github

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/net"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/network"
)

// resetCache isolates the in-memory cache and the disk location for one
// test.
func resetCache(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "version_list.json")

	previousPath, previousFetch := versionListPath, fetchRemote
	versionListPath = func() (string, error) { return path, nil }
	fetchRemote = fetchReleasesRemote
	sharedCache.Store(nil)
	t.Cleanup(func() {
		versionListPath, fetchRemote = previousPath, previousFetch
		sharedCache.Store(nil)
	})
	return path
}

// redirectLoadConfig swaps the config seam for one test.
func redirectLoadConfig(t *testing.T, cfg config.AppConfig, err error) {
	t.Helper()
	previous := loadConfig
	loadConfig = func() (config.AppConfig, error) { return cfg, err }
	t.Cleanup(func() { loadConfig = previous })
}

func sampleRelease(tag string) network.GitHubRelease {
	return network.GitHubRelease{TagName: tag, Name: tag, HTMLURL: "https://github.com/x"}
}

func TestFetchReleasesUsesTheFreshCacheWithoutNetwork(t *testing.T) {
	path := resetCache(t)
	sharedCache.Store(&releasesCache{
		Releases:    []network.GitHubRelease{sampleRelease("v4.0.0")},
		FetchedAtMs: nowMs(),
	})

	var fetched bool
	fetchRemote = func(context.Context, *net.Client) ([]network.GitHubRelease, error) {
		fetched = true
		return nil, errors.New("must not be called")
	}

	releases, err := FetchReleases(context.Background(), nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if fetched || len(releases) != 1 || releases[0].TagName != "v4.0.0" {
		t.Errorf("releases = %+v fetched = %v", releases, fetched)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("a cache hit must not rewrite the disk file")
	}
}

func TestFetchReleasesRefreshesExpiredCacheAndPersists(t *testing.T) {
	resetCache(t)
	sharedCache.Store(&releasesCache{
		Releases:    []network.GitHubRelease{sampleRelease("stale")},
		FetchedAtMs: uint64(time.Now().Add(-releasesCacheTTL - time.Minute).UnixMilli()),
	})

	fetchRemote = func(context.Context, *net.Client) ([]network.GitHubRelease, error) {
		return []network.GitHubRelease{sampleRelease("v4.1.0")}, nil
	}

	releases, err := FetchReleases(context.Background(), nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(releases) != 1 || releases[0].TagName != "v4.1.0" {
		t.Fatalf("releases = %+v", releases)
	}

	// The refreshed list is persisted and reloadable.
	loaded := loadReleasesCacheFromDisk()
	if loaded == nil || len(loaded.Releases) != 1 || loaded.Releases[0].TagName != "v4.1.0" {
		t.Fatalf("persisted cache = %+v", loaded)
	}
}

func TestFetchReleasesFallsBackToStaleCacheWhenRefreshFails(t *testing.T) {
	resetCache(t)
	sharedCache.Store(&releasesCache{
		Releases:    []network.GitHubRelease{sampleRelease("stale")},
		FetchedAtMs: uint64(time.Now().Add(-2 * releasesCacheTTL).UnixMilli()),
	})

	fetchRemote = func(context.Context, *net.Client) ([]network.GitHubRelease, error) {
		return nil, errors.New("network down")
	}

	releases, err := FetchReleases(context.Background(), nil, false)
	if err != nil {
		t.Fatalf("a stale cache must absorb the refresh error: %v", err)
	}
	if len(releases) != 1 || releases[0].TagName != "stale" {
		t.Errorf("stale releases = %+v", releases)
	}
}

func TestFetchReleasesReportsFailureWithoutAnyCache(t *testing.T) {
	resetCache(t)
	fetchRemote = func(context.Context, *net.Client) ([]network.GitHubRelease, error) {
		return nil, errors.New("network down")
	}

	if _, err := FetchReleases(context.Background(), nil, true); err == nil {
		t.Error("a failed first fetch must surface the error")
	}
}

func TestFetchReleasesForceRefreshBypassesTheFreshCache(t *testing.T) {
	resetCache(t)
	sharedCache.Store(&releasesCache{
		Releases:    []network.GitHubRelease{sampleRelease("cached")},
		FetchedAtMs: nowMs(),
	})

	fetchRemote = func(context.Context, *net.Client) ([]network.GitHubRelease, error) {
		return []network.GitHubRelease{sampleRelease("fresh")}, nil
	}

	releases, err := FetchReleases(context.Background(), nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(releases) != 1 || releases[0].TagName != "fresh" {
		t.Errorf("forced refresh = %+v", releases)
	}
}

func TestInitReleasesCacheLoadsTheDiskFile(t *testing.T) {
	resetCache(t)

	cache := &releasesCache{
		Releases:    []network.GitHubRelease{sampleRelease("v4.2.0")},
		FetchedAtMs: nowMs(),
	}
	sharedCache.Store(cache)
	saveReleasesCacheToDisk(cache)

	sharedCache.Store(nil)
	InitReleasesCache()
	loaded := sharedCache.Load()
	if loaded == nil || len(loaded.Releases) != 1 || loaded.Releases[0].TagName != "v4.2.0" {
		t.Fatalf("disk cache was not loaded: %+v", loaded)
	}
}

func TestLoadReleasesCacheToleratesCorruption(t *testing.T) {
	path := resetCache(t)
	if err := os.WriteFile(path, []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if loaded := loadReleasesCacheFromDisk(); loaded != nil {
		t.Errorf("corrupted cache loaded as %+v", loaded)
	}
}

func TestGetSourceArchiveURLsFallsBackToDirectWithoutConfig(t *testing.T) {
	resetCache(t)
	redirectLoadConfig(t, config.AppConfig{}, errors.New("config store unavailable"))

	releases := GetSourceArchiveURLs("v4.0.0")
	want := "https://github.com/AstrBotDevs/AstrBot/archive/v4.0.0.zip"
	if len(releases) != 1 || releases[0] != want {
		t.Errorf("direct fallback = %v", releases)
	}
}

func TestGetSourceArchiveURLsUsesTheConfiguredProxy(t *testing.T) {
	resetCache(t)
	cfg := config.DefaultAppConfig()
	cfg.GitHubProxy = "https://gh-proxy.example/"
	redirectLoadConfig(t, cfg, nil)

	releases := GetSourceArchiveURLs("v4.0.0")
	want := []string{
		"https://gh-proxy.example/https://github.com/AstrBotDevs/AstrBot/archive/v4.0.0.zip",
		"https://github.com/AstrBotDevs/AstrBot/archive/v4.0.0.zip",
	}
	if len(releases) != 2 || releases[0] != want[0] || releases[1] != want[1] {
		t.Errorf("proxied chain = %v", releases)
	}
}
