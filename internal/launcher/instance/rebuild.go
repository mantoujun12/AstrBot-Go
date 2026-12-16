package instance

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

// RebuildInstanceManifestResult reports how many records a rebuild found.
type RebuildInstanceManifestResult struct {
	Instances int `json:"instances"`
	Versions  int `json:"versions"`
}

// RebuildInstanceManifestFromDisk scans the data directory and rewrites the
// version and instance records in the manifest, preserving saved dashboard
// credentials for surviving instances.
func RebuildInstanceManifestFromDisk() (RebuildInstanceManifestResult, error) {
	installedVersions, err := scanInstalledVersions()
	if err != nil {
		return RebuildInstanceManifestResult{}, err
	}
	instances, err := scanInstances()
	if err != nil {
		return RebuildInstanceManifestResult{}, err
	}
	instanceCount := len(instances)
	versionCount := len(installedVersions)

	if err := config.WithManifestMut(func(manifest *config.AppManifest) error {
		manifest.InstalledVersions = installedVersions
		manifest.Instances = mergeRecoveredInstances(instances, manifest.Instances)
		rebuiltIDs := make(map[string]struct{}, len(manifest.Instances))
		for id := range manifest.Instances {
			rebuiltIDs[id] = struct{}{}
		}
		tracked := make([]string, 0, len(manifest.TrackedInstancesSnapshot))
		for _, id := range manifest.TrackedInstancesSnapshot {
			if _, ok := rebuiltIDs[id]; ok {
				tracked = append(tracked, id)
			}
		}
		manifest.TrackedInstancesSnapshot = tracked
		return nil
	}); err != nil {
		return RebuildInstanceManifestResult{}, err
	}

	return RebuildInstanceManifestResult{Instances: instanceCount, Versions: versionCount}, nil
}

// mergeRecoveredInstances keeps the dashboard login of every instance that
// survives a rebuild; the recovered record cannot read it back from the
// instance directory.
func mergeRecoveredInstances(recovered, existing map[string]config.InstanceConfig) map[string]config.InstanceConfig {
	merged := make(map[string]config.InstanceConfig, len(recovered))
	for id, instance := range recovered {
		if saved, ok := existing[id]; ok {
			instance.DashboardUsername = saved.DashboardUsername
			instance.DashboardPassword = saved.DashboardPassword
		}
		merged[id] = instance
	}
	return merged
}

func scanInstalledVersions() ([]config.InstalledVersion, error) {
	versionsDir, err := paths.VersionsDir()
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(versionsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []config.InstalledVersion{}, nil
		}
		return nil, apperr.Io(fmt.Sprintf("Failed to read versions dir: %v", err))
	}
	if !info.IsDir() {
		return []config.InstalledVersion{}, nil
	}
	entries, err := os.ReadDir(versionsDir)
	if err != nil {
		return nil, apperr.Io(fmt.Sprintf("Failed to read versions dir: %v", err))
	}

	versions := make([]config.InstalledVersion, 0, len(entries))
	for _, entry := range entries {
		path := filepath.Join(versionsDir, entry.Name())
		info, err := entry.Info()
		if err != nil {
			return nil, apperr.Io(err.Error())
		}
		if !info.Mode().IsRegular() {
			continue
		}
		version, found := strings.CutSuffix(entry.Name(), ".zip")
		if !found {
			continue
		}
		versions = append(versions, config.InstalledVersion{
			Version: version,
			ZipPath: path,
		})
	}
	return versions, nil
}

func scanInstances() (map[string]config.InstanceConfig, error) {
	instancesDir, err := paths.InstancesDir()
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(instancesDir)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]config.InstanceConfig{}, nil
		}
		return nil, apperr.Io(fmt.Sprintf("Failed to read instances dir: %v", err))
	}
	if !info.IsDir() {
		return map[string]config.InstanceConfig{}, nil
	}
	entries, err := os.ReadDir(instancesDir)
	if err != nil {
		return nil, apperr.Io(fmt.Sprintf("Failed to read instances dir: %v", err))
	}

	instances := make(map[string]config.InstanceConfig)
	now := formatCreatedAt(time.Now())
	for _, entry := range entries {
		entryInfo, err := entry.Info()
		if err != nil {
			return nil, apperr.Io(err.Error())
		}
		if !entryInfo.IsDir() {
			continue
		}
		instanceID := entry.Name()
		if err := ValidateInstanceID(instanceID); err != nil {
			slog.Warn(fmt.Sprintf("Skipping invalid instance directory %s: %v", instanceID, err))
			continue
		}
		instanceDir := filepath.Join(instancesDir, instanceID)
		if !looksLikeInstanceDir(instanceDir) {
			slog.Warn("Skipping instance directory without recognizable content: " + redact.PathName(instanceDir))
			continue
		}
		version, ok := readPyprojectVersion(instanceDir)
		if !ok {
			slog.Warn(fmt.Sprintf("Skipping instance %s because core/pyproject.toml has no project.version", instanceID))
			continue
		}
		record := defaultInstanceRecord(defaultInstanceName(instanceID), version, 0, now)
		instances[instanceID] = record
	}
	return instances, nil
}

func looksLikeInstanceDir(instanceDir string) bool {
	coreDir := filepath.Join(instanceDir, "core")
	return pathExists(filepath.Join(instanceDir, "venv")) ||
		pathExists(filepath.Join(coreDir, "main.py")) ||
		pathExists(filepath.Join(coreDir, "data")) ||
		pathExists(filepath.Join(coreDir, "pyproject.toml")) ||
		pathExists(filepath.Join(coreDir, "requirements.txt"))
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func readPyprojectVersion(instanceDir string) (string, bool) {
	pyprojectPath := filepath.Join(instanceDir, "core", "pyproject.toml")
	content, err := os.ReadFile(pyprojectPath)
	if err != nil {
		return "", false
	}
	var parsed struct {
		Project struct {
			Version any `toml:"version"`
		} `toml:"project"`
	}
	if _, err := toml.Decode(string(content), &parsed); err != nil {
		slog.Warn(fmt.Sprintf("Failed to parse %s: %v", redact.PathName(pyprojectPath), err))
		return "", false
	}
	version, ok := parsed.Project.Version.(string)
	if !ok {
		return "", false
	}
	version = strings.TrimSpace(version)
	if version == "" {
		return "", false
	}
	if strings.HasPrefix(version, "v") {
		return version, true
	}
	return "v" + version, true
}

func defaultInstanceName(instanceID string) string {
	runes := []rune(instanceID)
	if len(runes) > 8 {
		runes = runes[:8]
	}
	return "Rev " + string(runes)
}
