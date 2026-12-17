package component

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"sync"
	"time"

	"golang.org/x/mod/semver"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/fsops"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/github"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/net"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/network"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/platform"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

const (
	componentUpdateCacheTTLMs = 8 * 60 * 60 * 1000
	keyNodejs                 = "nodejs"
	keyUV                     = "uv"
	keyPython312              = "python312"
	pythonUpdateMajor         = "3.12"
)

var (
	latestCacheMu sync.RWMutex
	latestCache   = map[string]CachedLatest{}
)

// CachedLatest is one cached latest-version resolution.
type CachedLatest struct {
	Version     string `json:"version"`
	FetchedAtMs uint64 `json:"fetched_at_ms"`
}

// ComponentUpdateState describes one component's update status.
type ComponentUpdateState string

const (
	UpdateAvailable ComponentUpdateState = "available"
	UpdateUpToDate  ComponentUpdateState = "up_to_date"
	UpdateDisabled  ComponentUpdateState = "disabled"
	UpdateUnknown   ComponentUpdateState = "unknown"
	UpdateError     ComponentUpdateState = "error"
)

// ComponentUpdateInfo is one component's update check result.
type ComponentUpdateInfo struct {
	ComponentID      string               `json:"component_id"`
	RuntimeID        string               `json:"runtime_id"`
	InstalledVersion *string              `json:"installed_version"`
	LatestVersion    *string              `json:"latest_version"`
	State            ComponentUpdateState `json:"state"`
	Error            *string              `json:"error"`
}

// ComponentUpdateCheckResult is the full component update check response.
type ComponentUpdateCheckResult struct {
	CheckEnabled bool                  `json:"check_enabled"`
	Components   []ComponentUpdateInfo `json:"components"`
}

func nowMs() uint64 {
	return uint64(time.Now().UnixMilli())
}

// InitComponentUpdatesCache loads the on-disk update cache into memory.
func InitComponentUpdatesCache() {
	loaded := loadCacheFromDisk()
	latestCacheMu.Lock()
	latestCache = loaded
	latestCacheMu.Unlock()
}

func loadCacheFromDisk() map[string]CachedLatest {
	path, err := paths.ComponentUpdatesCachePath()
	if err != nil {
		return map[string]CachedLatest{}
	}
	content, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]CachedLatest{}
		}
		slog.Warn("Failed to read component updates cache from " + redact.PathName(path) + ": " + err.Error())
		return map[string]CachedLatest{}
	}
	cache := map[string]CachedLatest{}
	if err := json.Unmarshal(content, &cache); err != nil {
		slog.Warn("Failed to parse component updates cache from " + redact.PathName(path) + ": " + err.Error())
		return map[string]CachedLatest{}
	}
	return cache
}

func saveCacheToDisk(entries map[string]CachedLatest) {
	if err := paths.EnsureDataDirs(); err != nil {
		slog.Warn("Failed to ensure data dirs before saving component updates cache: " + err.Error())
		return
	}
	path, err := paths.ComponentUpdatesCachePath()
	if err != nil {
		slog.Warn("Failed to resolve component updates cache path: " + err.Error())
		return
	}
	tempPath, err := fsops.UniqueSiblingPath(path, "tmp")
	if err != nil {
		slog.Warn("Failed to prepare temp file for component updates cache: " + err.Error())
		return
	}
	payload, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		slog.Warn("Failed to serialize component updates cache: " + err.Error())
		return
	}
	if err := os.WriteFile(tempPath, payload, 0o666); err != nil {
		_ = os.Remove(tempPath)
		slog.Warn("Failed to write component updates cache to " + redact.PathName(path) + ": " + err.Error())
		return
	}
	if err := fsops.ReplaceFileAtomically(tempPath, path); err != nil {
		_ = os.Remove(tempPath)
		slog.Warn("Failed to write component updates cache to " + redact.PathName(path) + ": " + err.Error())
	}
}

type cacheDecision int

const (
	cacheFresh cacheDecision = iota
	cacheStale
	cacheMiss
)

func decideCached(entry *CachedLatest, now uint64, forceRefresh bool) (cacheDecision, string) {
	if entry == nil {
		return cacheMiss, ""
	}
	elapsed := uint64(0)
	if now > entry.FetchedAtMs {
		elapsed = now - entry.FetchedAtMs
	}
	if !forceRefresh && elapsed < componentUpdateCacheTTLMs {
		return cacheFresh, entry.Version
	}
	return cacheStale, entry.Version
}

func resolveWithCache(ctx context.Context, key string, forceRefresh bool, fetch func(context.Context) (string, error)) (string, string) {
	latestCacheMu.RLock()
	var cached *CachedLatest
	if entry, ok := latestCache[key]; ok {
		copied := entry
		cached = &copied
	}
	latestCacheMu.RUnlock()

	if decision, version := decideCached(cached, nowMs(), forceRefresh); decision == cacheFresh {
		return version, ""
	}

	version, err := fetch(ctx)
	if err == nil {
		entry := CachedLatest{Version: version, FetchedAtMs: nowMs()}
		latestCacheMu.Lock()
		latestCache[key] = entry
		snapshot := make(map[string]CachedLatest, len(latestCache))
		for cacheKey, value := range latestCache {
			snapshot[cacheKey] = value
		}
		latestCacheMu.Unlock()
		saveCacheToDisk(snapshot)
		return version, ""
	}

	message := redact.Text(err.Error())
	if cached != nil {
		slog.Warn("Component update check for " + key + " failed, serving stale cache: " + message)
		return cached.Version, ""
	}
	return "", message
}

func parseSemver(value string) (string, bool) {
	trimmed := normalizeVersionPrefix(value)
	candidate := "v" + trimmed
	if !semver.IsValid(candidate) {
		return "", false
	}
	return candidate, true
}

func isNewer(latest, installed string) (bool, bool) {
	latestVersion, ok := parseSemver(latest)
	if !ok {
		return false, false
	}
	installedVersion, ok := parseSemver(installed)
	if !ok {
		return false, false
	}
	return semver.Compare(latestVersion, installedVersion) > 0, true
}

type latestResolution struct {
	ok      bool
	version string
	errMsg  string
}

func buildComponentUpdateInfo(componentID ComponentID, runtimeID string, installedVersion *string, resolved *latestResolution) ComponentUpdateInfo {
	info := ComponentUpdateInfo{
		ComponentID:      componentID.DirName(),
		RuntimeID:        runtimeID,
		InstalledVersion: installedVersion,
	}
	if resolved == nil {
		info.State = UpdateDisabled
		return info
	}
	if !resolved.ok {
		info.State = UpdateError
		info.Error = new(resolved.errMsg)
		return info
	}
	latest := normalizeVersionPrefix(resolved.version)
	info.LatestVersion = &latest
	if installedVersion == nil {
		info.State = UpdateUnknown
		return info
	}
	newer, comparable := isNewer(latest, *installedVersion)
	if !comparable {
		info.State = UpdateUnknown
		return info
	}
	if newer {
		info.State = UpdateAvailable
	} else {
		info.State = UpdateUpToDate
	}
	return info
}

func resolveLatestNodejs(ctx context.Context, client *net.Client, cfg *config.AppConfig, forceRefresh bool) (string, string) {
	return resolveWithCache(ctx, keyNodejs, forceRefresh, func(ctx context.Context) (string, error) {
		roots := network.NodejsDownloadRoots(cfg)
		latest, err := FetchLatestLTSVersion(ctx, client, roots)
		if err != nil {
			return "", err
		}
		return normalizeVersionPrefix(latest), nil
	})
}

func resolveLatestUV(ctx context.Context, client *net.Client, forceRefresh bool) (string, string) {
	return resolveWithCache(ctx, keyUV, forceRefresh, func(ctx context.Context) (string, error) {
		return FetchLatestUVVersion(ctx, client)
	})
}

func resolveLatestPython(ctx context.Context, client *net.Client, cfg *config.AppConfig, forceRefresh bool) (string, string) {
	return resolveWithCache(ctx, keyPython312, forceRefresh, func(ctx context.Context) (string, error) {
		archTarget, err := platform.GetPythonArchTarget()
		if err != nil {
			return "", apperr.Python(err.Error())
		}
		if base := network.PythonMirror(cfg); base != "" {
			assetNames, err := fetchPythonAssetNames(ctx, client, base)
			if err != nil {
				return "", err
			}
			_, version, ok := selectPythonAssetInMirror(assetNames, pythonUpdateMajor, archTarget)
			if !ok {
				return "", apperr.Python("No Python " + pythonUpdateMajor + " asset found in mirror for current platform")
			}
			return version, nil
		}
		releases, err := github.FetchPythonReleases(ctx, client)
		if err != nil {
			return "", err
		}
		_, version, ok := selectPythonAssetInReleases(releases, pythonUpdateMajor, archTarget)
		if !ok {
			return "", apperr.Python("No Python " + pythonUpdateMajor + " build found for current platform")
		}
		return version, nil
	})
}

type installedVersions struct {
	nodejs    *string
	uv        *string
	python312 *string
}

func gatherInstalledVersions() installedVersions {
	return installedVersions{
		nodejs: CachedRuntimeVersion("nodejs/nodejs", DetectNodejsVersion),
		uv:     CachedRuntimeVersion("uv/uv", DetectUVVersion),
		python312: CachedRuntimeVersion("python/"+runtimePy312, func() *string {
			return PythonRuntimeVersion(runtimePy312)
		}),
	}
}

// CheckComponentUpdates resolves the latest runtime versions and compares
// them with the locally installed versions.
func CheckComponentUpdates(ctx context.Context, forceRefresh bool) (ComponentUpdateCheckResult, error) {
	cfg, err := config.LoadConfig()
	if err != nil {
		return ComponentUpdateCheckResult{}, err
	}
	checkEnabled := cfg.CheckComponentUpdate
	installed := gatherInstalledVersions()

	if !checkEnabled {
		return ComponentUpdateCheckResult{
			CheckEnabled: false,
			Components: []ComponentUpdateInfo{
				buildComponentUpdateInfo(ComponentPython, runtimePy312, installed.python312, nil),
				buildComponentUpdateInfo(ComponentNodejs, "nodejs", installed.nodejs, nil),
				buildComponentUpdateInfo(ComponentUV, "uv", installed.uv, nil),
			},
		}, nil
	}

	client, err := RuntimeClient(&cfg)
	if err != nil {
		return ComponentUpdateCheckResult{}, err
	}

	var wg sync.WaitGroup
	var nodeVersion, nodeErr string
	var uvVersion, uvErr string
	var pythonVersion, pythonErr string
	wg.Add(3)
	go func() {
		defer wg.Done()
		nodeVersion, nodeErr = resolveLatestNodejs(ctx, client, &cfg, forceRefresh)
	}()
	go func() {
		defer wg.Done()
		uvVersion, uvErr = resolveLatestUV(ctx, client, forceRefresh)
	}()
	go func() {
		defer wg.Done()
		pythonVersion, pythonErr = resolveLatestPython(ctx, client, &cfg, forceRefresh)
	}()
	wg.Wait()

	toResolution := func(version, errMsg string) *latestResolution {
		if errMsg != "" {
			return &latestResolution{ok: false, errMsg: errMsg}
		}
		return &latestResolution{ok: true, version: version}
	}

	return ComponentUpdateCheckResult{
		CheckEnabled: true,
		Components: []ComponentUpdateInfo{
			buildComponentUpdateInfo(ComponentPython, runtimePy312, installed.python312, toResolution(pythonVersion, pythonErr)),
			buildComponentUpdateInfo(ComponentNodejs, "nodejs", installed.nodejs, toResolution(nodeVersion, nodeErr)),
			buildComponentUpdateInfo(ComponentUV, "uv", installed.uv, toResolution(uvVersion, uvErr)),
		},
	}, nil
}
