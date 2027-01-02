// Package diagnostics exports redacted diagnostic bundles for bug reports.
package diagnostics

import (
	"archive/zip"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/component"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/fsops"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/logbus"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

// Summary describes one exported diagnostics bundle.
type Summary struct {
	Path       string `json:"path"`
	FileCount  uint32 `json:"file_count"`
	TotalBytes uint64 `json:"total_bytes"`
}

func redactProxyURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.Contains(trimmed, "://") {
		return redact.URLForLog(trimmed)
	}
	if index := strings.LastIndex(trimmed, "@"); index >= 0 {
		return "***@" + trimmed[index+1:]
	}
	return trimmed
}

func redactConfigSnapshot(cfg config.AppConfig) config.AppConfig {
	snapshot := cfg
	snapshot.ProxyPassword = ""
	snapshot.GitHubProxy = redactProxyURL(snapshot.GitHubProxy)
	snapshot.ProxyURL = redactProxyURL(snapshot.ProxyURL)
	snapshot.PyPIMirror = redactProxyURL(snapshot.PyPIMirror)
	snapshot.NodejsMirror = redactProxyURL(snapshot.NodejsMirror)
	snapshot.NpmRegistry = redactProxyURL(snapshot.NpmRegistry)
	snapshot.PythonMirror = redactProxyURL(snapshot.PythonMirror)
	snapshot.UvMirror = redactProxyURL(snapshot.UvMirror)
	return snapshot
}

func redactedConfigJSON() ([]byte, error) {
	cfg, err := config.LoadConfig()
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(redactConfigSnapshot(cfg), "", "  ")
}

func redactedManifestJSON() ([]byte, error) {
	manifest, err := config.LoadManifest()
	if err != nil {
		return nil, err
	}
	snapshot := manifest
	snapshot.Instances = make(map[string]config.InstanceConfig, len(manifest.Instances))
	for id, instance := range manifest.Instances {
		instance.DashboardPassword = ""
		snapshot.Instances[id] = instance
	}
	return json.MarshalIndent(snapshot, "", "  ")
}

func infoJSON() ([]byte, error) {
	payload := struct {
		AppVersion string                       `json:"app_version"`
		OS         string                       `json:"os"`
		Arch       string                       `json:"arch"`
		Generated  string                       `json:"generated_at"`
		Components component.ComponentsSnapshot `json:"components"`
	}{
		AppVersion: "1.0.0",
		OS:         runtime.GOOS,
		Arch:       runtime.GOARCH,
		Generated:  time.Now().Format(time.RFC3339),
		Components: component.BuildComponentsSnapshot(),
	}
	return json.MarshalIndent(payload, "", "  ")
}

func classifyLogFileName(name string) (string, bool, bool) {
	if !strings.HasSuffix(name, ".log") {
		return "", false, false
	}
	stem := strings.TrimSuffix(name, ".log")
	if source, ok := logbus.SanitizeSource(stem); ok {
		return source, true, true
	}
	index := strings.LastIndex(stem, ".")
	if index < 0 {
		return "", false, false
	}
	source, ok := logbus.SanitizeSource(stem[:index])
	if !ok {
		return "", false, false
	}
	generation, err := strconv.ParseUint(stem[index+1:], 10, 32)
	if err != nil || generation < 1 {
		return "", false, false
	}
	return source, false, true
}

func collectLogFiles() []struct{ name, path string } {
	dataDir, err := paths.DataDir()
	if err != nil {
		return nil
	}
	dir := filepath.Join(dataDir, "logs")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	files := make([]struct{ name, path string }, 0)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		source, current, ok := classifyLogFileName(name)
		if !ok || (source != "system" && !current) {
			continue
		}
		files = append(files, struct{ name, path string }{name: name, path: filepath.Join(dir, name)})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].name < files[j].name })
	return files
}

func addTextEntry(writer *zip.Writer, name string, content []byte) error {
	header := &zip.FileHeader{Name: name, Method: zip.Deflate}
	entry, err := writer.CreateHeader(header)
	if err != nil {
		return apperr.Io(err.Error())
	}
	if _, err := entry.Write(content); err != nil {
		return apperr.Io(err.Error())
	}
	return nil
}

func validateDestination(dest string) error {
	if dest == "" {
		return apperr.Other("Diagnostics destination is empty")
	}
	if !filepath.IsAbs(dest) {
		return apperr.Other("Diagnostics destination must be an absolute path")
	}
	if info, err := os.Stat(dest); err == nil && info.IsDir() {
		return apperr.Other("Diagnostics destination is an existing directory")
	}
	parent := filepath.Dir(dest)
	if info, err := os.Stat(parent); err != nil || !info.IsDir() {
		return apperr.Other("Diagnostics destination directory does not exist")
	}
	return nil
}

// Export writes a redacted diagnostics zip atomically to destination.
func Export(destination string) (Summary, error) {
	if err := validateDestination(destination); err != nil {
		return Summary{}, err
	}
	tempPath, file, err := fsops.CreateUniqueSiblingFile(destination, "zip")
	if err != nil {
		return Summary{}, apperr.Io(err.Error())
	}
	cleanup := func() {
		_ = file.Close()
		_ = os.Remove(tempPath)
	}
	writer := zip.NewWriter(file)
	count := uint32(0)
	writeEntry := func(name string, content []byte) error {
		if err := addTextEntry(writer, name, content); err != nil {
			return err
		}
		count++
		return nil
	}
	infoBytes, err := infoJSON()
	if err != nil {
		cleanup()
		return Summary{}, err
	}
	if err := writeEntry("info.json", infoBytes); err != nil {
		cleanup()
		return Summary{}, err
	}
	configBytes, err := redactedConfigJSON()
	if err != nil {
		cleanup()
		return Summary{}, err
	}
	if err := writeEntry("config.json", configBytes); err != nil {
		cleanup()
		return Summary{}, err
	}
	manifestBytes, err := redactedManifestJSON()
	if err != nil {
		cleanup()
		return Summary{}, err
	}
	if err := writeEntry("manifest.json", manifestBytes); err != nil {
		cleanup()
		return Summary{}, err
	}
	for _, logFile := range collectLogFiles() {
		content, readErr := os.ReadFile(logFile.path)
		if readErr != nil {
			slog.Warn("Skipping unreadable log file " + redact.PathName(logFile.path) + ": " + readErr.Error())
			continue
		}
		redacted := redact.Text(string(content))
		if err := writeEntry("logs/"+logFile.name, []byte(redacted)); err != nil {
			cleanup()
			return Summary{}, err
		}
	}
	if err := writer.Close(); err != nil {
		cleanup()
		return Summary{}, apperr.Io("Failed to finalize diagnostics bundle: " + err.Error())
	}
	if err := file.Sync(); err != nil {
		cleanup()
		return Summary{}, apperr.Io("Failed to flush diagnostics bundle: " + err.Error())
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(tempPath)
		return Summary{}, apperr.Io(err.Error())
	}
	if err := fsops.ReplaceFileAtomically(tempPath, destination); err != nil {
		_ = os.Remove(tempPath)
		return Summary{}, apperr.Io(err.Error())
	}
	var totalBytes uint64
	if info, err := os.Stat(destination); err == nil {
		totalBytes = uint64(info.Size())
	}
	return Summary{Path: destination, FileCount: count, TotalBytes: totalBytes}, nil
}
