// Package component manages the runtime components (Python, Node.js, uv)
// installed under the launcher data directory.
package component

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/archive"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/i18n"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/net"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/network"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/platform"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
	"golang.org/x/mod/semver"
)

const uvLatestReleaseAPI = "https://api.github.com/repos/astral-sh/uv/releases/latest"

// IsUVInstalled reports whether both uv and uvx exist in the uv component
// directory.
func IsUVInstalled() bool {
	uvDir, err := paths.ComponentDir("uv")
	if err != nil {
		return false
	}
	if _, err := os.Stat(paths.UVExePath(uvDir)); err != nil {
		return false
	}
	if _, err := os.Stat(paths.UVxExePath(uvDir)); err != nil {
		return false
	}
	return true
}

// DetectUVVersion detects the installed uv version.
func DetectUVVersion() *string {
	dir, err := paths.ComponentDir("uv")
	if err != nil {
		return nil
	}
	raw := ProbeExeVersion(paths.UVExePath(dir))
	if raw == nil {
		return nil
	}
	return ParseVersionOutput(*raw, "uv ")
}

func parseUVReleaseTag(tag string) (string, bool) {
	trimmed := strings.TrimSpace(tag)
	version := strings.TrimPrefix(strings.TrimPrefix(trimmed, "v"), "V")
	if !semver.IsValid("v" + version) {
		return "", false
	}
	return version, true
}

// FetchLatestUVVersion resolves the latest uv release tag from GitHub.
func FetchLatestUVVersion(ctx context.Context, client *net.Client) (string, error) {
	cfg, err := config.LoadConfig()
	if err != nil {
		return "", err
	}
	url := network.WrapWithProxy(cfg.GitHubProxy, uvLatestReleaseAPI)
	release, err := net.FetchJSON[network.GitHubRelease](ctx, client, url)
	if err != nil {
		return "", err
	}
	version, ok := parseUVReleaseTag(release.TagName)
	if !ok {
		return "", apperr.Network("Unexpected uv release tag from GitHub: " + release.TagName)
	}
	return version, nil
}

// GetUVExecutable returns the uv executable path, or an error when uv is not
// installed.
func GetUVExecutable() (string, error) {
	dir, err := paths.ComponentDir("uv")
	if err != nil {
		return "", apperr.Io(err.Error())
	}
	exe := paths.UVExePath(dir)
	if _, err := os.Stat(exe); err != nil {
		return "", apperr.Other(i18n.Current().UVNotInstalled())
	}
	return exe, nil
}

// ClearUVCache runs `uv cache clean` against the component cache directory.
func ClearUVCache(ctx context.Context) error {
	if !IsUVInstalled() {
		return apperr.Other(i18n.Current().UVNotInstalled())
	}
	exe, err := GetUVExecutable()
	if err != nil {
		return err
	}
	cacheDir, err := paths.UVCacheDir()
	if err != nil {
		return apperr.Io(err.Error())
	}
	cmd := exec.CommandContext(ctx, exe, "cache", "clean", "--cache-dir", cacheDir)
	platform.HideWindow(cmd)
	output, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return apperr.Io(i18n.Current().UVCacheRunFailed(ctx.Err().Error()))
		}
		if exitErr, ok := err.(*exec.ExitError); ok {
			status := exitErr.ProcessState.String()
			stderr := strings.TrimSpace(string(exitErr.Stderr))
			return apperr.Io(i18n.Current().UVCacheCleanFailed(status, redact.Text(stderr)))
		}
		return apperr.Io(i18n.Current().UVCacheRunFailed(err.Error()))
	}
	_ = output
	slog.Info("uv cache cleared")
	return nil
}

func detectInstalledUVVersion(exe string) string {
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "--version")
	platform.HideWindow(cmd)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err == nil {
		if parsed := ParseVersionOutput(stdout.String(), "uv "); parsed != nil {
			return *parsed
		}
		return "latest"
	}
	slog.Warn("Failed to detect installed uv version after install")
	return "latest"
}

func installUV(ctx context.Context, client *net.Client, emit DownloadProgressEmitter) (ComponentActionResult, error) {
	if IsUVInstalled() {
		return newResult(ResultAlreadyInstalled, "uv 已安装"), nil
	}
	version, err := doInstallUV(ctx, client, emit)
	if err != nil {
		return ComponentActionResult{}, err
	}
	return resultWithVersions(ResultInstalled, []string{version}, "已安装 uv："+version), nil
}

func uninstallUV() (ComponentActionResult, error) {
	dir, err := paths.ComponentDir("uv")
	if err != nil {
		return ComponentActionResult{}, apperr.Io(err.Error())
	}
	if _, statErr := os.Stat(dir); statErr == nil {
		if err := os.RemoveAll(dir); err != nil {
			return ComponentActionResult{}, apperr.Io("Failed to remove uv: " + err.Error())
		}
		return newResult(ResultUninstalled, "已卸载 uv"), nil
	}
	return newResult(ResultNotInstalled, "uv 组件未安装"), nil
}

func reinstallUV(ctx context.Context, client *net.Client, emit DownloadProgressEmitter) (ComponentActionResult, error) {
	version, err := doInstallUV(ctx, client, emit)
	if err != nil {
		return ComponentActionResult{}, err
	}
	return resultWithVersions(ResultReinstalled, []string{version}, "已重新安装 uv："+version), nil
}

func doInstallUV(ctx context.Context, client *net.Client, emit DownloadProgressEmitter) (string, error) {
	targetDir, err := paths.ComponentDir("uv")
	if err != nil {
		return "", apperr.Io(err.Error())
	}
	archiveName, err := platform.GetUvArchiveName()
	if err != nil {
		return "", apperr.Io("Unsupported platform: " + err.Error())
	}
	var urls, checksumURLs []string
	if cfg, cfgErr := config.LoadConfig(); cfgErr == nil {
		urls = network.UvDownloadURLs(&cfg, archiveName)
		checksumURLs = network.UvChecksumURLs(&cfg)
	} else {
		urls = []string{"https://github.com/astral-sh/uv/releases/latest/download/" + archiveName}
		checksumURLs = []string{"https://github.com/astral-sh/uv/releases/latest/download/sha256.sum"}
	}
	archiveInfo := ComponentArchive{URLs: urls, FileName: archiveName, ChecksumURLs: checksumURLs}
	archivePath := filepath.Join(targetDir, archiveName)
	format := archive.FormatTarGz
	if strings.HasSuffix(archiveName, ".zip") {
		format = archive.FormatZip
	}
	if err := installFromArchiveWithProgress(ctx, client, archiveInfo, targetDir, archivePath, format, "uv", emit); err != nil {
		return "", err
	}
	uvExe := paths.UVExePath(targetDir)
	if _, err := os.Stat(uvExe); err != nil {
		return "", apperr.Io("uv extracted but executable not found: " + redact.PathName(uvExe))
	}
	uvxExe := paths.UVxExePath(targetDir)
	if _, err := os.Stat(uvxExe); err != nil {
		return "", apperr.Io("uv extracted but uvx executable not found: " + redact.PathName(uvxExe))
	}
	return detectInstalledUVVersion(uvExe), nil
}
