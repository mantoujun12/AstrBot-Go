// Package network owns the launcher's network policy: mirror and proxy
// URL chains, the connectivity-test source resolution, and the HTTP
// clients built from the app configuration.
package network

import (
	"fmt"
	"strings"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
)

const (
	// AstrBotRepo is the tracked upstream repository.
	AstrBotRepo = "AstrBotDevs/AstrBot"

	// PythonReleasesAPI lists the python-build-standalone releases used by
	// runtime downloads and probes.
	PythonReleasesAPI = "https://api.github.com/repos/astral-sh/python-build-standalone/releases?per_page=10"

	githubProbeURL     = "https://github.com/AstrBotDevs/AstrBot/archive/refs/heads/master.zip"
	nodeDefaultMirror  = "https://nodejs.org/dist"
	npmDefaultRegistry = "https://registry.npmjs.org"
	nodeIndexFile      = "index.json"
	npmProbePackage    = "vue"
	pythonProbeSuffix  = "-install_only_stripped.tar.gz"
)

// NormalizeDefaultIndex returns the PyPI simple index for a mirror value,
// defaulting to the official index and appending "/simple" exactly once.
func NormalizeDefaultIndex(pypiMirror string) string {
	if strings.TrimSpace(pypiMirror) == "" {
		return "https://pypi.org/simple"
	}

	mirror := strings.TrimSuffix(strings.TrimSpace(pypiMirror), "/")
	if strings.HasSuffix(mirror, "/simple") {
		return mirror
	}
	return mirror + "/simple"
}

// JoinURL joins a base URL and a path without duplicating or dropping the
// slash.
func JoinURL(base, path string) string {
	return strings.TrimSuffix(base, "/") + "/" + strings.TrimPrefix(path, "/")
}

// WrapWithProxy prefixes a URL with a GitHub proxy. If proxy is empty, the
// original URL is returned unchanged.
func WrapWithProxy(proxyAddress, rawURL string) string {
	if proxyAddress == "" {
		return rawURL
	}
	return strings.TrimSuffix(proxyAddress, "/") + "/" + rawURL
}

// BuildAPIURL builds the AstrBot releases API URL, optionally using a
// GitHub proxy. A proxy wraps the full original URL, for example
// `https://cdn.gh-proxy.org/https://api.github.com/...`.
func BuildAPIURL(githubProxy string) string {
	raw := "https://api.github.com/repos/" + AstrBotRepo + "/releases?per_page=30"
	return WrapWithProxy(githubProxy, raw)
}

// BuildDownloadURL builds the direct GitHub source archive download URL
// for a release tag.
func BuildDownloadURL(tag string) string {
	return "https://github.com/" + AstrBotRepo + "/archive/" + tag + ".zip"
}

// pushUnique appends a URL unless an identical entry is already present.
func pushUnique(urls []string, url string) []string {
	for _, existing := range urls {
		if existing == url {
			return urls
		}
	}
	return append(urls, url)
}

// GitHubDownloadURLs builds the proxy-first download chain with the
// direct GitHub URL as the fallback. Without a configured proxy the
// proxied URL equals the direct one, so the chain collapses to the single
// direct URL.
func GitHubDownloadURLs(cfg *config.AppConfig, rawURL string) []string {
	urls := []string{WrapWithProxy(cfg.GitHubProxy, rawURL)}
	return pushUnique(urls, rawURL)
}

// AstrbotSourceArchiveURLs builds the source archive chain for a tag.
func AstrbotSourceArchiveURLs(cfg *config.AppConfig, tag string) []string {
	return GitHubDownloadURLs(cfg, BuildDownloadURL(tag))
}

// AstrbotDashboardArchiveURLs builds the dashboard archive chain for a
// tag: the registry first, then the GitHub release through the configured
// proxy followed by the direct GitHub fallback.
func AstrbotDashboardArchiveURLs(cfg *config.AppConfig, tag string) []string {
	tag = strings.TrimSpace(tag)
	registryURL := fmt.Sprintf("https://astrbot-registry.soulter.top/download/astrbot-dashboard/%s/dist.zip", tag)
	githubURL := "https://github.com/" + AstrBotRepo + "/releases/download/" + tag + "/AstrBot-" + tag + "-dashboard.zip"
	urls := []string{registryURL}
	for _, url := range GitHubDownloadURLs(cfg, githubURL) {
		urls = pushUnique(urls, url)
	}
	return urls
}

// UvDownloadURLs builds the ordered uv download chain: the configured
// mirror first, then the official GitHub release (through the configured
// proxy, then direct).
func UvDownloadURLs(cfg *config.AppConfig, archiveName string) []string {
	rawURL := "https://github.com/astral-sh/uv/releases/latest/download/" + archiveName
	urls := []string{}
	if base := uvMirrorOf(cfg); base != "" {
		urls = pushUnique(urls, JoinURL(base, archiveName))
	}
	for _, url := range GitHubDownloadURLs(cfg, rawURL) {
		urls = pushUnique(urls, url)
	}
	return urls
}

// UvChecksumURLs builds the download chain for uv's published sha256.sum
// checksum file.
func UvChecksumURLs(cfg *config.AppConfig) []string {
	return UvDownloadURLs(cfg, "sha256.sum")
}

// NodejsDownloadRoots lists the Node.js download roots: the configured
// mirror first, the official nodejs.org root as the fallback.
func NodejsDownloadRoots(cfg *config.AppConfig) []string {
	roots := []string{NodejsMirrorRoot(cfg.NodejsMirror)}
	return pushUnique(roots, nodeDefaultMirror)
}

// BuildMirrorPythonAssetDownloadURL joins a python mirror base with the
// asset name.
func BuildMirrorPythonAssetDownloadURL(base, assetName string) string {
	return JoinURL(base, assetName)
}

// PythonBuildStandaloneReleaseTag extracts the release tag encoded in an
// asset name as `cpython-<version>+<tag>-<target>-<flavor>.tar.gz`.
func PythonBuildStandaloneReleaseTag(assetName string) (string, bool) {
	_, rest, found := strings.Cut(assetName, "+")
	if !found {
		return "", false
	}
	tag, _, found := strings.Cut(rest, "-")
	if !found || tag == "" {
		return "", false
	}
	return tag, true
}

// PythonBuildStandaloneAssetURL builds the direct GitHub URL for a
// python-build-standalone asset name. GitHub encodes the `+` separator as
// `%2B` in asset download URLs.
func PythonBuildStandaloneAssetURL(assetName string) (string, bool) {
	tag, found := PythonBuildStandaloneReleaseTag(assetName)
	if !found {
		return "", false
	}
	return "https://github.com/astral-sh/python-build-standalone/releases/download/" +
		tag + "/" + strings.ReplaceAll(assetName, "+", "%2B"), true
}

// BuildGithubPythonAssetDownloadURL wraps a python-build-standalone asset
// URL with the configured GitHub proxy.
func BuildGithubPythonAssetDownloadURL(cfg *config.AppConfig, githubURL string) string {
	return WrapWithProxy(cfg.GitHubProxy, githubURL)
}

// NodejsMirrorRoot normalizes the configured Node.js mirror root,
// defaulting to the official one.
func NodejsMirrorRoot(value string) string {
	trimmed := strings.TrimSuffix(strings.TrimSpace(value), "/")
	if trimmed == "" {
		return nodeDefaultMirror
	}
	return trimmed
}

// NpmRegistry returns the configured npm registry, or "" for the
// official one.
func NpmRegistry(value string) string {
	return strings.TrimSpace(value)
}

// DefaultIndex returns the effective PyPI simple index for the config.
func DefaultIndex(cfg *config.AppConfig) string {
	return NormalizeDefaultIndex(cfg.PyPIMirror)
}

// PythonMirror returns the configured python mirror base, or "" when
// downloads go to GitHub directly.
func PythonMirror(cfg *config.AppConfig) string {
	return strings.TrimSpace(cfg.PythonMirror)
}

func uvMirrorOf(cfg *config.AppConfig) string {
	return strings.TrimSpace(cfg.UvMirror)
}

// AstrbotReleasesAPIURL returns the AstrBot releases API URL for the
// config's GitHub proxy.
func AstrbotReleasesAPIURL(cfg *config.AppConfig) string {
	return BuildAPIURL(cfg.GitHubProxy)
}
