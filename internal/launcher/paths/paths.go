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
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/fsops"
)

// Data directory validation errors, mapped to localized messages by callers.
var (
	ErrDataDirEmpty       = errors.New("the data directory is empty")
	ErrDataDirNotAbsolute = errors.New("the data directory is not an absolute path")
	ErrDataDirIsFile      = errors.New("the data directory points at a file")
	ErrConfigDirUnknown   = errors.New("the application config directory could not be determined")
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
	cacheMu      sync.RWMutex
	cacheLoaded  bool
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

// DefaultDataDir returns the default data directory (~/.astrbot_go).
func DefaultDataDir() (string, error) {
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

// ValidateDataDir checks a user-provided data directory path.
func ValidateDataDir(dir string) error {
	if dir == "" {
		return ErrDataDirEmpty
	}
	if !filepath.IsAbs(dir) {
		return ErrDataDirNotAbsolute
	}
	if info, err := os.Stat(dir); err == nil && !info.IsDir() {
		return ErrDataDirIsFile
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
	if err := ValidateDataDir(dir); err != nil {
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
	dir, err := DefaultDataDir()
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
	cacheMu.RLock()
	if cacheLoaded {
		dir, mode, err := resolvedDir, resolvedMode, resolveErr
		cacheMu.RUnlock()
		return dir, mode, err
	}
	cacheMu.RUnlock()

	cacheMu.Lock()
	defer cacheMu.Unlock()
	if !cacheLoaded {
		resolvedDir, resolvedMode, resolveErr = resolveDataDir()
		cacheLoaded = true
	}
	return resolvedDir, resolvedMode, resolveErr
}

// resetForTest re-resolves the cached data directory on the next use.
func resetForTest() {
	cacheMu.Lock()
	cacheLoaded = false
	resolvedDir = ""
	resolvedMode = ""
	resolveErr = nil
	cacheMu.Unlock()
}

// persistDataDirOverride writes or removes the override file atomically.
func persistDataDirOverride(newDir string) error {
	configDir := launcherConfigDir()
	if configDir == "" {
		return ErrConfigDirUnknown
	}
	overridePath := filepath.Join(configDir, dataDirOverrideFile)

	if newDir == "" {
		if err := os.Remove(overridePath); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}

	if err := ValidateDataDir(newDir); err != nil {
		return err
	}
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return err
	}
	payload, err := json.Marshal(dataDirOverride{DataDir: newDir})
	if err != nil {
		return err
	}
	tempPath, err := fsops.UniqueSiblingPath(overridePath, "tmp")
	if err != nil {
		return err
	}
	if err := os.WriteFile(tempPath, payload, 0o666); err != nil {
		_ = os.Remove(tempPath)
		return err
	}
	if err := fsops.ReplaceFileAtomically(tempPath, overridePath); err != nil {
		_ = os.Remove(tempPath)
		return err
	}
	return nil
}

// SetDataDirOverride persists a data directory override, or removes it to
// fall back to the default when newDir is empty, and re-resolves the cache.
func SetDataDirOverride(newDir string) error {
	if err := persistDataDirOverride(newDir); err != nil {
		return err
	}
	dir, mode, resolveFailure := resolveDataDir()
	cacheMu.Lock()
	resolvedDir, resolvedMode, resolveErr = dir, mode, resolveFailure
	cacheLoaded = true
	cacheMu.Unlock()
	if resolveFailure != nil {
		return resolveFailure
	}
	slog.Info("Data directory mode: " + string(mode))
	return nil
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

// PythonRuntimeDir returns the directory of a managed Python runtime line
// (for example py310 or py312).
func PythonRuntimeDir(runtime string) (string, error) {
	root, err := ComponentDir("python")
	if err != nil {
		return "", err
	}
	return filepath.Join(root, runtime), nil
}

// PythonExePath returns the Python executable inside a standalone runtime
// directory.
func PythonExePath(pythonDir string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(pythonDir, "python.exe")
	}
	return filepath.Join(pythonDir, "bin", "python3")
}

// VenvPython returns the Python executable inside a virtual environment.
func VenvPython(venvDir string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(venvDir, "Scripts", "python.exe")
	}
	return filepath.Join(venvDir, "bin", "python")
}

// NodeExePath returns the Node.js executable inside a component directory.
func NodeExePath(nodeDir string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(nodeDir, "node.exe")
	}
	return filepath.Join(nodeDir, "bin", "node")
}

// NpmExePath returns the npm executable inside a component directory.
func NpmExePath(nodeDir string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(nodeDir, "npm.cmd")
	}
	return filepath.Join(nodeDir, "bin", "npm")
}

// NpxExePath returns the npx executable inside a component directory.
func NpxExePath(nodeDir string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(nodeDir, "npx.cmd")
	}
	return filepath.Join(nodeDir, "bin", "npx")
}

// NodeBinDir returns the directory holding the standalone Node.js binaries.
func NodeBinDir(nodeDir string) string {
	if runtime.GOOS == "windows" {
		return nodeDir
	}
	return filepath.Join(nodeDir, "bin")
}

// NodeJSNpmPrefix returns the component-level npm install prefix.
func NodeJSNpmPrefix() (string, error) {
	return ComponentDir("nodejs")
}

// NodeJSNpmCache returns the component-level npm cache directory.
func NodeJSNpmCache() (string, error) {
	root, err := ComponentDir("nodejs")
	if err != nil {
		return "", err
	}
	return filepath.Join(root, ".npm_cache"), nil
}

// NodeJSShimDir returns the directory holding generated node/npm/npx shims.
func NodeJSShimDir() (string, error) {
	root, err := ComponentDir("nodejs")
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "shims"), nil
}

// NpmPrefixBinDir returns the bin directory under an npm prefix.
func NpmPrefixBinDir(prefix string) string {
	if runtime.GOOS == "windows" {
		return prefix
	}
	return filepath.Join(prefix, "bin")
}

// NpmPrefixModulesDir returns the node_modules directory under an npm
// prefix.
func NpmPrefixModulesDir(prefix string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(prefix, "node_modules")
	}
	return filepath.Join(prefix, "lib", "node_modules")
}

// UVCacheDir returns the component-level uv cache directory.
func UVCacheDir() (string, error) {
	root, err := ComponentDir("uv")
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "cache"), nil
}

// ComponentUpdatesCachePath returns the path to the component update cache.
func ComponentUpdatesCachePath() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "component_updates.json"), nil
}

// BackupsDir returns the directory storing instance backups.
func BackupsDir() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "backups"), nil
}
