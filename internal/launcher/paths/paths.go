// Package paths resolves the launcher data directory and the record files
// stored inside it.
//
// The data directory is chosen with the same priority as the previous Rust
// backend: a user-configured override file first, then the portable
// directory next to the executable when the marker opts in, and otherwise
// the per-user default (~/.astrbot_go). The override lives outside the
// data directory precisely so it can redirect it.
package paths

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

const (
	// LauncherConfigSubdir is the directory (under the OS config directory)
	// used for launcher-internal files that must live outside the
	// user-selectable data directory, such as the data directory override
	// itself.
	LauncherConfigSubdir = "com.github.mantoujun12.astrbot-go"

	// dataDirOverrideFile stores the user-configured data directory override.
	dataDirOverrideFile = ".data-dir.json"

	// portableMarkerFile opts an install into portable mode: the data
	// directory is rooted next to the executable instead of the per-user
	// default.
	portableMarkerFile = "portable.txt"

	// portableDataDir is the directory (next to the executable) used as the
	// data directory in portable mode. An existing directory also opts in,
	// so unzipping the portable build and adding `data/` by hand works
	// without the marker.
	portableDataDir = "data"

	// defaultDataDirName is the per-user default data directory name.
	defaultDataDirName = ".astrbot_go"
)

// Mode records which source selected the current data directory.
type Mode string

const (
	// ModeOverride is a user-configured override from the settings page.
	ModeOverride Mode = "override"
	// ModePortable marks a portable install: the marker file or a `data/`
	// directory sits next to the executable.
	ModePortable Mode = "portable"
	// ModeDefault is the per-user default location (~/.astrbot_go).
	ModeDefault Mode = "default"
)

// Test seams for the environment lookups; production uses the os functions.
var (
	homeDirFn    = os.UserHomeDir
	configDirFn  = os.UserConfigDir
	executableFn = os.Executable
)

var (
	resolveOnce  sync.Once
	resolvedDir  string
	resolvedMode Mode
	resolveErr   error
)

// launcherConfigDir returns `<config_dir>/com.github.mantoujun12.astrbot-go`
// or "" when the OS config directory is unknown.
func launcherConfigDir() string {
	dir, err := configDirFn()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, LauncherConfigSubdir)
}

// defaultDataDir returns the default data directory (~/.astrbot_go).
func defaultDataDir() (string, error) {
	home, err := homeDirFn()
	if err != nil {
		return "", fmt.Errorf("cannot find home directory: %w", err)
	}
	return filepath.Join(home, defaultDataDirName), nil
}

// portableDataDirFor returns `<exe_dir>/data` when the portable marker file
// or an existing data directory sits next to the executable, else "".
func portableDataDirFor(exeDir string) string {
	dataDir := filepath.Join(exeDir, portableDataDir)
	if isRegularFile(filepath.Join(exeDir, portableMarkerFile)) || isDir(dataDir) {
		return dataDir
	}
	return ""
}

// validateDataDir checks a user-provided data directory path.
func validateDataDir(dir string) error {
	if dir == "" {
		return fmt.Errorf("the data directory is empty")
	}
	if !filepath.IsAbs(dir) {
		return fmt.Errorf("the data directory is not an absolute path")
	}
	if info, err := os.Stat(dir); err == nil && !info.IsDir() {
		return fmt.Errorf("the data directory points at a file")
	}
	return nil
}

// dataDirOverride is the shape of the override file on disk.
type dataDirOverride struct {
	DataDir string `json:"data_dir"`
}

// loadDataDirOverride loads the data directory override from disk, if any.
// A corrupted or invalid override is ignored with a warning.
func loadDataDirOverride() string {
	configDir := launcherConfigDir()
	if configDir == "" {
		return ""
	}
	content, err := os.ReadFile(filepath.Join(configDir, dataDirOverrideFile))
	if err != nil {
		return ""
	}
	var override dataDirOverride
	if err := json.Unmarshal(content, &override); err != nil {
		slog.Warn("Data dir override file is corrupted, ignoring it: " + err.Error())
		return ""
	}
	dir := strings.TrimSpace(override.DataDir)
	if err := validateDataDir(dir); err != nil {
		slog.Warn("Stored data dir override is invalid, ignoring it: " + filepath.Base(dir))
		return ""
	}
	return dir
}

// resolveDataDir picks the data directory from the candidates in priority
// order: an explicit user-set override always wins over the portable
// marker, because a configured location must keep applying even from a
// portable install.
func resolveDataDir() (string, Mode, error) {
	if dir := loadDataDirOverride(); dir != "" {
		return dir, ModeOverride, nil
	}
	portable, err := resolvePortableDataDir()
	if err != nil {
		return "", "", fmt.Errorf("cannot locate the executable: %w", err)
	}
	if portable != "" {
		return portable, ModePortable, nil
	}
	dir, err := defaultDataDir()
	if err != nil {
		return "", "", err
	}
	return dir, ModeDefault, nil
}

// resolvePortableDataDir resolves the portable candidate from the
// executable location, or "" when the install is not portable.
func resolvePortableDataDir() (string, error) {
	exe, err := executableFn()
	if err != nil {
		return "", err
	}
	return portableDataDirFor(filepath.Dir(exe)), nil
}

func resolveCached() (string, Mode, error) {
	resolveOnce.Do(func() {
		resolvedDir, resolvedMode, resolveErr = resolveDataDir()
	})
	return resolvedDir, resolvedMode, resolveErr
}

// resetForTest re-resolves the cached data directory on the next use.
func resetForTest() {
	resolveOnce = sync.Once{}
}

// DataDir returns the root data directory for the application.
func DataDir() (string, error) {
	dir, _, err := resolveCached()
	return dir, err
}

// DataDirMode returns the mode that selected the current data directory,
// for startup logging.
func DataDirMode() (Mode, error) {
	_, mode, err := resolveCached()
	return mode, err
}

// ConfigJSONPath returns the path to the unified application config JSON
// file.
func ConfigJSONPath() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// ManifestJSONPath returns the path to the unified application manifest
// JSON file.
func ManifestJSONPath() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "manifest.json"), nil
}

// EnsureDataDirs ensures all required data directories exist.
func EnsureDataDirs() error {
	base, err := DataDir()
	if err != nil {
		return err
	}
	subdirs := []string{"components", "versions", "instances", "backups"}
	if err := os.MkdirAll(base, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Base(base), err)
	}
	for _, name := range subdirs {
		dir := filepath.Join(base, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create %s: %w", name, err)
		}
	}
	return nil
}

// ComponentsDir returns the root directory for runtime components.
func ComponentsDir() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "components"), nil
}

// ComponentDir returns a specific runtime component's directory.
func ComponentDir(name string) (string, error) {
	root, err := ComponentsDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, name), nil
}

// VersionsDir returns the directory storing downloaded version archives.
func VersionsDir() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "versions"), nil
}

// VersionZipPath returns the archive path for a version tag.
func VersionZipPath(version string) (string, error) {
	dir, err := VersionsDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, version+".zip"), nil
}

// InstancesDir returns the directory containing all instance roots.
func InstancesDir() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "instances"), nil
}

// InstanceDir returns the root directory for an instance.
func InstanceDir(instanceID string) (string, error) {
	dir, err := InstancesDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, instanceID), nil
}

// InstanceCoreDir returns the extracted core directory for an instance.
func InstanceCoreDir(instanceID string) (string, error) {
	dir, err := InstanceDir(instanceID)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "core"), nil
}

// InstanceVenvDir returns the virtual environment directory for an instance.
func InstanceVenvDir(instanceID string) (string, error) {
	dir, err := InstanceDir(instanceID)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "venv"), nil
}

// UVExePath returns the uv executable path inside a uv component directory.
func UVExePath(uvDir string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(uvDir, "uv.exe")
	}
	return filepath.Join(uvDir, "uv")
}

// UVxExePath returns the uvx executable path inside a uv component directory.
func UVxExePath(uvDir string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(uvDir, "uvx.exe")
	}
	return filepath.Join(uvDir, "uvx")
}

// VersionListCachePath returns the path to the releases cache file.
func VersionListCachePath() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "version_list.json"), nil
}

func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
