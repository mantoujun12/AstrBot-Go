package network

import (
	"context"
	"fmt"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/net"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/platform"
)

// NetworkSourceKind identifies a source in the network connectivity test.
type NetworkSourceKind string

const (
	SourceGitHub NetworkSourceKind = "github"
	SourcePypi   NetworkSourceKind = "pypi"
	SourceNodejs NetworkSourceKind = "nodejs"
	SourceNpm    NetworkSourceKind = "npm"
	SourcePython NetworkSourceKind = "python"
	SourceUv     NetworkSourceKind = "uv"
)

// Valid reports whether the kind is one of the known tags.
func (k NetworkSourceKind) Valid() bool {
	switch k {
	case SourceGitHub, SourcePypi, SourceNodejs, SourceNpm, SourcePython, SourceUv:
		return true
	default:
		return false
	}
}

// nodeIndexEntry is one row of a Node.js release index.
type nodeIndexEntry struct {
	Version string `json:"version"`
}

// npmMetadata carries the dist-tags of an npm package.
type npmMetadata struct {
	DistTags map[string]string `json:"dist-tags"`
}

// latestStableNodeVersion picks the highest stable version from a Node.js
// release index.
func latestStableNodeVersion(entries []nodeIndexEntry) (string, bool) {
	best := ""
	for _, entry := range entries {
		raw := strings.TrimSpace(entry.Version)
		version := strings.TrimPrefix(raw, "v")
		if !semver.IsValid("v" + version) {
			continue
		}
		if semver.Prerelease("v"+version) != "" {
			continue
		}
		if best == "" || semver.Compare("v"+version, "v"+best) > 0 {
			best = version
		}
	}
	return best, best != ""
}

func nodejsArchiveName(version, osName, arch string) string {
	return fmt.Sprintf("node-v%s-%s-%s.%s", version, osName, arch, platform.NodeArchiveExt())
}

func nodejsArchiveURL(root, version string) (string, error) {
	osName, arch, err := platform.GetNodejsOsArch()
	if err != nil {
		return "", apperr.Io("Unsupported platform: " + err.Error())
	}
	return JoinURL(root, "v"+version+"/"+nodejsArchiveName(version, osName, arch)), nil
}

func npmTarballURL(registry, version string) string {
	path := npmProbePackage + "/-/" + npmProbePackage + "-" + version + ".tgz"
	return JoinURL(registry, path)
}

// selectPythonProbeAsset picks the newest stable python-build-standalone
// asset matching the platform.
func selectPythonProbeAsset(releases []GitHubRelease, archTarget string) *GitHubAsset {
	suffix := "-" + archTarget + pythonProbeSuffix

	for i := range releases {
		if releases[i].Prerelease {
			continue
		}
		for j := range releases[i].Assets {
			asset := &releases[i].Assets[j]
			if strings.HasPrefix(asset.Name, "cpython-") && strings.HasSuffix(asset.Name, suffix) {
				return asset
			}
		}
	}
	return nil
}

func pythonProbeAssetURL(cfg *config.AppConfig, mirror string, asset *GitHubAsset) string {
	if mirror != "" {
		return BuildMirrorPythonAssetDownloadURL(mirror, asset.Name)
	}
	return BuildGithubPythonAssetDownloadURL(cfg, asset.BrowserDownloadURL)
}

func pythonProbeURL(ctx context.Context, value string, cfg *config.AppConfig, client *net.Client, allowLocalDNS bool) (string, error) {
	archTarget, err := platform.GetPythonArchTarget()
	if err != nil {
		return "", apperr.Python(err.Error())
	}
	apiURL := WrapWithProxy(cfg.GitHubProxy, PythonReleasesAPI)
	releases, err := net.FetchJSONChecked[[]GitHubRelease](ctx, client, apiURL, allowLocalDNS)
	if err != nil {
		return "", err
	}

	asset := selectPythonProbeAsset(releases, archTarget)
	if asset == nil {
		return "", apperr.Python(fmt.Sprintf("No Python build found for platform %s", archTarget))
	}
	return pythonProbeAssetURL(cfg, strings.TrimSpace(value), asset), nil
}

// SourceProbeURL builds the URL that represents a source in the
// connectivity test.
//
// Node.js, npm, and Python resolve a real archive first so the speed test
// does not measure metadata. PyPI is the other kind with an extra step:
// the returned URL is the index page, which the probe parses to find a
// real wheel.
func SourceProbeURL(ctx context.Context, kind NetworkSourceKind, value string, cfg *config.AppConfig, client *net.Client, allowLocalDNS bool) (string, error) {
	value = strings.TrimSpace(value)

	switch kind {
	case SourceGitHub:
		return WrapWithProxy(value, githubProbeURL), nil
	case SourcePypi:
		index := NormalizeDefaultIndex(value)
		return JoinURL(index, "pip/"), nil
	case SourceNodejs:
		root := NodejsMirrorRoot(value)
		indexURL := JoinURL(root, nodeIndexFile)
		entries, err := net.FetchJSONChecked[[]nodeIndexEntry](ctx, client, indexURL, allowLocalDNS)
		if err != nil {
			return "", err
		}
		version, found := latestStableNodeVersion(entries)
		if !found {
			return "", apperr.Network("No stable Node.js release found at " + indexURL)
		}
		return nodejsArchiveURL(root, version)
	case SourceNpm:
		registry := NpmRegistry(value)
		if registry == "" {
			registry = npmDefaultRegistry
		}
		metadataURL := JoinURL(registry, npmProbePackage)
		metadata, err := net.FetchJSONChecked[npmMetadata](ctx, client, metadataURL, allowLocalDNS)
		if err != nil {
			return "", err
		}
		version := metadata.DistTags["latest"]
		if version == "" {
			return "", apperr.Network("No latest version in npm metadata from " + registry)
		}
		return npmTarballURL(registry, version), nil
	case SourcePython:
		return pythonProbeURL(ctx, value, cfg, client, allowLocalDNS)
	case SourceUv:
		archiveName, err := platform.GetUvArchiveName()
		if err != nil {
			return "", apperr.Io("Unsupported platform: " + err.Error())
		}
		if value == "" {
			rawURL := "https://github.com/astral-sh/uv/releases/latest/download/" + archiveName
			return WrapWithProxy(cfg.GitHubProxy, rawURL), nil
		}
		return JoinURL(value, archiveName), nil
	default:
		return "", apperr.Other("Unknown network source: " + string(kind))
	}
}
