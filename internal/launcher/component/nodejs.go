package component

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/archive"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/net"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/network"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/platform"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

// NodeVersionEntry is one entry from the Node.js dist index.json.
type NodeVersionEntry struct {
	Version string   `json:"version"`
	LTS     LtsField `json:"lts"`
}

// LtsField mirrors Node's `lts` field, which is false or an LTS line name.
type LtsField struct {
	Name  string
	IsLTS bool
}

// UnmarshalJSON accepts either a boolean or a string.
func (f *LtsField) UnmarshalJSON(data []byte) error {
	var flag bool
	if err := json.Unmarshal(data, &flag); err == nil {
		f.IsLTS = false
		f.Name = ""
		return nil
	}
	var name string
	if err := json.Unmarshal(data, &name); err == nil {
		f.IsLTS = true
		f.Name = name
		return nil
	}
	return fmt.Errorf("invalid lts field: %s", string(data))
}

// SelectLatestLTS picks the first LTS entry from a newest-first index.
func SelectLatestLTS(entries []NodeVersionEntry) (string, bool) {
	for _, entry := range entries {
		if entry.LTS.IsLTS {
			return entry.Version, true
		}
	}
	return "", false
}

// FetchLatestLTSVersion resolves the latest LTS version from the first
// reachable download root.
func FetchLatestLTSVersion(ctx context.Context, client *net.Client, roots []string) (string, error) {
	var lastErr error
	for _, root := range roots {
		indexURL := network.JoinURL(root, "index.json")
		entries, err := net.FetchJSON[[]NodeVersionEntry](ctx, client, indexURL)
		if err == nil {
			if version, ok := SelectLatestLTS(entries); ok {
				return version, nil
			}
			lastErr = apperr.Network("No LTS version found in Node.js version index at " + indexURL)
			continue
		}
		lastErr = err
	}
	if lastErr != nil {
		return "", lastErr
	}
	return "", apperr.Network("No Node.js download root configured")
}

// IsNodejsInstalled reports whether the Node.js executable exists.
func IsNodejsInstalled() bool {
	dir, err := paths.ComponentDir("nodejs")
	if err != nil {
		return false
	}
	_, err = os.Stat(paths.NodeExePath(dir))
	return err == nil
}

// DetectNodejsVersion detects the installed Node.js version.
func DetectNodejsVersion() *string {
	dir, err := paths.ComponentDir("nodejs")
	if err != nil {
		return nil
	}
	raw := ProbeExeVersion(paths.NodeExePath(dir))
	if raw == nil {
		return nil
	}
	return ParseVersionOutput(*raw, "v")
}

func installNodejs(ctx context.Context, client *net.Client, emit DownloadProgressEmitter) (ComponentActionResult, error) {
	if IsNodejsInstalled() {
		return newResult(ResultAlreadyInstalled, "Node.js (LTS) 已安装"), nil
	}
	version, err := doInstallNodejs(ctx, client, emit)
	if err != nil {
		return ComponentActionResult{}, err
	}
	return resultWithVersions(ResultInstalled, []string{version}, "已安装 Node.js (LTS)："+version), nil
}

func uninstallNodejs() (ComponentActionResult, error) {
	dir, err := paths.ComponentDir("nodejs")
	if err != nil {
		return ComponentActionResult{}, apperr.Io(err.Error())
	}
	if _, statErr := os.Stat(dir); statErr == nil {
		if err := os.RemoveAll(dir); err != nil {
			return ComponentActionResult{}, apperr.Io("Failed to remove Node.js: " + err.Error())
		}
		return newResult(ResultUninstalled, "已卸载 Node.js (LTS)"), nil
	}
	return newResult(ResultNotInstalled, "Node.js (LTS) 组件未安装"), nil
}

func reinstallNodejs(ctx context.Context, client *net.Client, emit DownloadProgressEmitter) (ComponentActionResult, error) {
	version, err := doInstallNodejs(ctx, client, emit)
	if err != nil {
		return ComponentActionResult{}, err
	}
	return resultWithVersions(ResultReinstalled, []string{version}, "已重新安装 Node.js (LTS)："+version), nil
}

func doInstallNodejs(ctx context.Context, client *net.Client, emit DownloadProgressEmitter) (string, error) {
	targetDir, err := paths.ComponentDir("nodejs")
	if err != nil {
		return "", apperr.Io(err.Error())
	}
	var roots []string
	if cfg, cfgErr := config.LoadConfig(); cfgErr == nil {
		roots = network.NodejsDownloadRoots(&cfg)
	} else {
		roots = []string{"https://nodejs.org/dist"}
	}
	version, err := FetchLatestLTSVersion(ctx, client, roots)
	if err != nil {
		return "", err
	}
	osName, arch, err := platform.GetNodejsOsArch()
	if err != nil {
		return "", apperr.Io("Unsupported platform: " + err.Error())
	}
	isWindows := osName == "win"
	ext := "tar.gz"
	if isWindows {
		ext = "zip"
	}
	filename := fmt.Sprintf("node-%s-%s-%s.%s", version, osName, arch, ext)
	urls := make([]string, 0, len(roots))
	checksumURLs := make([]string, 0, len(roots))
	for _, root := range roots {
		urls = append(urls, network.JoinURL(root, version+"/"+filename))
		checksumURLs = append(checksumURLs, network.JoinURL(root, version+"/SHASUMS256.txt"))
	}
	archiveInfo := ComponentArchive{URLs: urls, FileName: filename, ChecksumURLs: checksumURLs}
	archivePath := filepath.Join(targetDir, "node.tar.gz")
	format := archive.FormatTarGz
	if isWindows {
		archivePath = filepath.Join(targetDir, "node.zip")
		format = archive.FormatZip
	}
	if err := installFromArchiveWithProgress(ctx, client, archiveInfo, targetDir, archivePath, format, "nodejs", emit); err != nil {
		return "", err
	}
	nodeExe := paths.NodeExePath(targetDir)
	if _, err := os.Stat(nodeExe); err != nil {
		return "", apperr.Io("Node.js " + version + " extracted but node executable not found: " + redact.PathName(nodeExe))
	}
	npmExe := paths.NpmExePath(targetDir)
	if _, err := os.Stat(npmExe); err != nil {
		return "", apperr.Io("Node.js " + version + " extracted but npm executable not found: " + redact.PathName(npmExe))
	}
	npxExe := paths.NpxExePath(targetDir)
	if _, err := os.Stat(npxExe); err != nil {
		return "", apperr.Io("Node.js " + version + " extracted but npx executable not found: " + redact.PathName(npxExe))
	}
	return version, nil
}

func normalizeVersionPrefix(value string) string {
	trimmed := strings.TrimSpace(value)
	if strings.HasPrefix(trimmed, "v") || strings.HasPrefix(trimmed, "V") {
		return trimmed[1:]
	}
	return trimmed
}
