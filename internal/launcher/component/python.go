package component

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/archive"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/github"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/net"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/network"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/platform"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

const (
	runtimePy310 = "py310"
	runtimePy312 = "py312"
)

type pythonRuntimeDescriptor struct {
	id    string
	label string
}

var pythonRuntimeVersions = [2]pythonRuntimeDescriptor{
	{runtimePy310, "Python 3.10"},
	{runtimePy312, "Python 3.12"},
}

// IsPythonComponentInstalled reports whether both managed Python runtimes
// exist.
func IsPythonComponentInstalled() bool {
	return isPythonRuntimeInstalled(runtimePy310) && isPythonRuntimeInstalled(runtimePy312)
}

// PythonRuntimeVersion detects the installed version of one Python runtime.
func PythonRuntimeVersion(runtime string) *string {
	runtimeDir, err := paths.PythonRuntimeDir(runtime)
	if err != nil {
		return nil
	}
	raw := ProbeExeVersion(paths.PythonExePath(runtimeDir))
	if raw == nil {
		return nil
	}
	return ParseVersionOutput(*raw, "Python ")
}

func requiresPython310(version string) bool {
	trimmed := strings.TrimPrefix(version, "v")
	parts := make([]uint64, 0, 3)
	for _, segment := range strings.Split(trimmed, ".") {
		value, err := strconv.ParseUint(segment, 10, 32)
		if err != nil {
			continue
		}
		parts = append(parts, value)
	}
	switch len(parts) {
	case 0:
		return false
	case 1:
		return parts[0] <= 4
	case 2:
		return parts[0] < 4 || (parts[0] == 4 && parts[1] <= 14)
	default:
		if parts[0] != 4 {
			return parts[0] < 4
		}
		if parts[1] != 14 {
			return parts[1] < 14
		}
		return parts[2] <= 6
	}
}

// GetPythonForVersion returns the Python executable for an AstrBot version.
func GetPythonForVersion(version string) (string, error) {
	runtime := runtimePy312
	if requiresPython310(version) {
		runtime = runtimePy310
	}
	runtimeDir, err := paths.PythonRuntimeDir(runtime)
	if err != nil {
		return "", apperr.Io(err.Error())
	}
	exe := paths.PythonExePath(runtimeDir)
	if _, err := os.Stat(exe); err != nil {
		return "", apperr.PythonNotInstalled()
	}
	return exe, nil
}

func isPythonRuntimeInstalled(runtime string) bool {
	runtimeDir, err := paths.PythonRuntimeDir(runtime)
	if err != nil {
		return false
	}
	_, err = os.Stat(paths.PythonExePath(runtimeDir))
	return err == nil
}

func installPython(ctx context.Context, client *net.Client, emit DownloadProgressEmitter) (ComponentActionResult, error) {
	if IsPythonComponentInstalled() {
		return newResult(ResultAlreadyInstalled, "Python 已安装"), nil
	}
	installed, err := installMissingPythonRuntimes(ctx, client, emit)
	if err != nil {
		return ComponentActionResult{}, err
	}
	if len(installed) == 0 {
		return newResult(ResultAlreadyInstalled, "Python 已安装"), nil
	}
	return resultWithVersions(ResultInstalled, installed, "已安装 Python："+strings.Join(installed, ", ")), nil
}

func uninstallPython() (ComponentActionResult, error) {
	removed := make([]string, 0, 2)
	for _, runtime := range []string{runtimePy310, runtimePy312} {
		dir, err := paths.PythonRuntimeDir(runtime)
		if err != nil {
			return ComponentActionResult{}, apperr.Io(err.Error())
		}
		if _, err := os.Stat(dir); err == nil {
			if err := os.RemoveAll(dir); err != nil {
				return ComponentActionResult{}, apperr.Io("Failed to remove Python runtime: " + err.Error())
			}
			removed = append(removed, filepath.Base(dir))
		}
	}
	if len(removed) == 0 {
		return newResult(ResultNotInstalled, "Python 组件未安装"), nil
	}
	return resultWithVersions(ResultUninstalled, removed, "已卸载 Python："+strings.Join(removed, ", ")), nil
}

func reinstallPython(ctx context.Context, client *net.Client, emit DownloadProgressEmitter) (ComponentActionResult, error) {
	componentLock.Lock()
	for _, runtime := range []string{runtimePy310, runtimePy312} {
		dir, err := paths.PythonRuntimeDir(runtime)
		if err != nil {
			componentLock.Unlock()
			return ComponentActionResult{}, apperr.Io(err.Error())
		}
		if _, err := os.Stat(dir); err == nil {
			if err := os.RemoveAll(dir); err != nil {
				componentLock.Unlock()
				label := runtime
				if runtime == runtimePy310 {
					label = "3.10"
				} else if runtime == runtimePy312 {
					label = "3.12"
				}
				return ComponentActionResult{}, apperr.Io("Failed to clean Python " + label + " runtime: " + err.Error())
			}
		}
	}
	componentLock.Unlock()

	installed, err := installMissingPythonRuntimes(ctx, client, emit)
	if err != nil {
		return ComponentActionResult{}, err
	}
	return resultWithVersions(ResultReinstalled, installed, "已重新安装 Python："+strings.Join(installed, ", ")), nil
}

func installMissingPythonRuntimes(ctx context.Context, client *net.Client, emit DownloadProgressEmitter) ([]string, error) {
	versions := make([]string, 0, 2)
	for _, runtime := range []struct {
		id    string
		major string
	}{
		{runtimePy310, "3.10"},
		{runtimePy312, "3.12"},
	} {
		if isPythonRuntimeInstalled(runtime.id) {
			continue
		}
		targetDir, err := paths.PythonRuntimeDir(runtime.id)
		if err != nil {
			return nil, apperr.Io(err.Error())
		}
		version, err := installPythonVersion(ctx, client, runtime.major, targetDir, emit)
		if err != nil {
			return nil, err
		}
		versions = append(versions, version)
	}
	return versions, nil
}

func installPythonVersion(ctx context.Context, client *net.Client, majorVersion, targetDir string, emit DownloadProgressEmitter) (string, error) {
	var archiveInfo ComponentArchive
	var pythonVersion string
	cfg, cfgErr := config.LoadConfig()
	if cfgErr == nil && network.PythonMirror(&cfg) != "" {
		var err error
		archiveInfo, pythonVersion, err = findMirrorPythonArchive(ctx, client, network.PythonMirror(&cfg), majorVersion, &cfg)
		if err != nil {
			return "", err
		}
	} else {
		var configPtr *config.AppConfig
		if cfgErr == nil {
			configPtr = &cfg
		}
		var err error
		archiveInfo, pythonVersion, err = findGithubPythonArchive(ctx, client, majorVersion, configPtr)
		if err != nil {
			return "", err
		}
	}

	archivePath := filepath.Join(targetDir, "python.tar.gz")
	if err := installFromArchiveWithProgress(ctx, client, archiveInfo, targetDir, archivePath, archive.FormatTarGz, "python", emit); err != nil {
		return "", err
	}
	pythonExe := paths.PythonExePath(targetDir)
	if _, err := os.Stat(pythonExe); err != nil {
		return "", apperr.Python("Python runtime extracted but executable not found: " + redact.PathName(pythonExe))
	}
	return pythonVersion, nil
}

func githubDownloadURLs(cfg *config.AppConfig, rawURL string) []string {
	if cfg == nil {
		return []string{rawURL}
	}
	return network.GitHubDownloadURLs(cfg, rawURL)
}

func githubPythonArchive(cfg *config.AppConfig, githubURL, version string) (ComponentArchive, string) {
	segments := strings.Split(githubURL, "/")
	fileName := decodeURLPathSegment(segments[len(segments)-1])
	sumsURL := ""
	if index := strings.LastIndex(githubURL, "/"); index >= 0 {
		sumsURL = githubURL[:index] + "/SHA256SUMS"
	}
	checksumURLs := make([]string, 0)
	if sumsURL != "" {
		checksumURLs = githubDownloadURLs(cfg, sumsURL)
	}
	return ComponentArchive{
		URLs:         githubDownloadURLs(cfg, githubURL),
		FileName:     fileName,
		ChecksumURLs: checksumURLs,
	}, version
}

func findMirrorPythonArchive(ctx context.Context, client *net.Client, base, majorVersion string, cfg *config.AppConfig) (ComponentArchive, string, error) {
	if majorVersion == "3.10" {
		url, version, err := platform.GetPython310Asset()
		if err != nil {
			return ComponentArchive{}, "", apperr.Python(err.Error())
		}
		archiveInfo, version := githubPythonArchive(cfg, url, version)
		return archiveInfo, version, nil
	}
	assetNames, err := fetchPythonAssetNames(ctx, client, base)
	if err != nil {
		return ComponentArchive{}, "", err
	}
	archTarget, err := platform.GetPythonArchTarget()
	if err != nil {
		return ComponentArchive{}, "", apperr.Python(err.Error())
	}
	assetName, version, ok := selectPythonAssetInMirror(assetNames, majorVersion, archTarget)
	if !ok {
		return ComponentArchive{}, "", apperr.Python("No Python " + majorVersion + " asset found in mirror for current platform")
	}
	urls := []string{network.BuildMirrorPythonAssetDownloadURL(base, assetName)}
	checksumURLs := []string{network.BuildMirrorPythonAssetDownloadURL(base, "SHA256SUMS")}
	if githubURL, found := network.PythonBuildStandaloneAssetURL(assetName); found {
		urls = append(urls, githubDownloadURLs(cfg, githubURL)...)
		if index := strings.LastIndex(githubURL, "/"); index >= 0 {
			checksumURLs = append(checksumURLs, githubDownloadURLs(cfg, githubURL[:index]+"/SHA256SUMS")...)
		}
	}
	return ComponentArchive{URLs: urls, FileName: assetName, ChecksumURLs: checksumURLs}, version, nil
}

func findGithubPythonArchive(ctx context.Context, client *net.Client, majorVersion string, cfg *config.AppConfig) (ComponentArchive, string, error) {
	if majorVersion == "3.10" {
		url, version, err := platform.GetPython310Asset()
		if err != nil {
			return ComponentArchive{}, "", apperr.Python(err.Error())
		}
		archiveInfo, version := githubPythonArchive(cfg, url, version)
		return archiveInfo, version, nil
	}
	releases, err := github.FetchPythonReleases(ctx, client)
	if err != nil {
		return ComponentArchive{}, "", err
	}
	archTarget, err := platform.GetPythonArchTarget()
	if err != nil {
		return ComponentArchive{}, "", apperr.Python(err.Error())
	}
	asset, version, ok := selectPythonAssetInReleases(releases, majorVersion, archTarget)
	if !ok {
		return ComponentArchive{}, "", apperr.Python("No Python " + majorVersion + " build found for current platform")
	}
	archiveInfo, version := githubPythonArchive(cfg, asset.BrowserDownloadURL, version)
	return archiveInfo, version, nil
}

func selectPythonAssetInReleases(releases []network.GitHubRelease, majorVersion, archTarget string) (*network.GitHubAsset, string, bool) {
	for index := range releases {
		release := &releases[index]
		names := make([]string, 0, len(release.Assets))
		for _, asset := range release.Assets {
			names = append(names, asset.Name)
		}
		selectedName, version, ok := selectPythonAssetInNames(names, majorVersion, archTarget)
		if !ok {
			continue
		}
		for assetIndex := range release.Assets {
			if release.Assets[assetIndex].Name == selectedName {
				return &release.Assets[assetIndex], version, true
			}
		}
	}
	return nil, "", false
}

func selectPythonAssetInMirror(assetNames []string, majorVersion, archTarget string) (string, string, bool) {
	return selectPythonAssetInNames(assetNames, majorVersion, archTarget)
}

func selectPythonAssetInNames(names []string, majorVersion, archTarget string) (string, string, bool) {
	prefix := "cpython-" + majorVersion
	suffix := archTarget + "-install_only_stripped.tar.gz"
	for _, name := range names {
		if strings.HasPrefix(name, prefix) && strings.HasSuffix(name, suffix) {
			version := majorVersion
			if rest, found := strings.CutPrefix(name, "cpython-"); found {
				if before, _, hasPlus := strings.Cut(rest, "+"); hasPlus {
					version = before
				} else {
					version = rest
				}
			}
			return name, version, true
		}
	}
	return "", "", false
}

func fetchPythonAssetNames(ctx context.Context, client *net.Client, base string) ([]string, error) {
	resp, err := net.SendGet(ctx, client, base, false)
	if err != nil {
		return nil, apperr.Network(redact.Text(err.Error()))
	}
	defer func() { _ = resp.Body.Close() }()
	if err := net.EnsureSuccessStatus(resp, func(detail string) error { return apperr.Network(detail) }); err != nil {
		return nil, err
	}
	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, apperr.Network("Failed to read response: " + err.Error())
	}
	body := string(bodyBytes)
	assetNames := make([]string, 0)
	for _, marker := range []string{`href="`, `href='`} {
		quote := marker[len(marker)-1]
		rest := body
		for {
			start := strings.Index(rest, marker)
			if start < 0 {
				break
			}
			fragment := rest[start+len(marker):]
			end := strings.IndexByte(fragment, quote)
			if end < 0 {
				break
			}
			pushPythonAssetCandidate(&assetNames, fragment[:end])
			rest = fragment[end+1:]
		}
	}
	if len(assetNames) == 0 {
		for _, token := range strings.Fields(body) {
			pushPythonAssetCandidate(&assetNames, token)
		}
	}
	if len(assetNames) == 0 {
		return nil, apperr.Python("Failed to parse python mirror asset list")
	}
	return assetNames, nil
}

func pushPythonAssetCandidate(assetNames *[]string, candidate string) {
	trimmed := strings.TrimSpace(candidate)
	trimmed = strings.Trim(trimmed, `"'`)
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" || strings.HasPrefix(trimmed, "?") || strings.HasPrefix(trimmed, "#") {
		return
	}
	parts := strings.Split(trimmed, "/")
	name := decodeURLPathSegment(parts[len(parts)-1])
	if !strings.HasSuffix(name, ".tar.gz") {
		return
	}
	for _, existing := range *assetNames {
		if existing == name {
			return
		}
	}
	*assetNames = append(*assetNames, name)
}

func decodeURLPathSegment(input string) string {
	bytes := []byte(input)
	decoded := make([]byte, 0, len(bytes))
	for index := 0; index < len(bytes); {
		if bytes[index] == '%' && index+2 < len(bytes) {
			hi, okHi := hexValue(bytes[index+1])
			lo, okLo := hexValue(bytes[index+2])
			if okHi && okLo {
				decoded = append(decoded, (hi<<4)|lo)
				index += 3
				continue
			}
		}
		decoded = append(decoded, bytes[index])
		index++
	}
	return string(decoded)
}

func hexValue(b byte) (byte, bool) {
	switch {
	case b >= '0' && b <= '9':
		return b - '0', true
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10, true
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10, true
	default:
		return 0, false
	}
}
