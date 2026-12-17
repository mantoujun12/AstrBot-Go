package instance

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/fsops"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/lockcheck"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
)

// InstanceConfigFile is one editable config file under an instance data dir.
type InstanceConfigFile struct {
	Name       string `json:"name"`
	Size       uint64 `json:"size"`
	ModifiedMs *int64 `json:"modified_ms"`
}

// GetInstanceDataDir validates the instance id and returns its data directory.
func GetInstanceDataDir(instanceID string) (string, error) {
	if err := ValidateInstanceID(instanceID); err != nil {
		return "", err
	}
	coreDir, err := paths.InstanceCoreDir(instanceID)
	if err != nil {
		return "", apperr.Io(err.Error())
	}
	dataDir := filepath.Join(coreDir, "data")
	if info, err := os.Stat(dataDir); err != nil || !info.IsDir() {
		return "", apperr.Io("Instance data directory does not exist")
	}
	return dataDir, nil
}

func isConfigFileName(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".json") || strings.HasSuffix(lower, ".yaml") || strings.HasSuffix(lower, ".yml")
}

func configFileEntry(name, path string) InstanceConfigFile {
	entry := InstanceConfigFile{Name: name}
	if info, err := os.Stat(path); err == nil {
		entry.Size = uint64(info.Size())
		if modified := info.ModTime(); !modified.IsZero() {
			ms := modified.UnixMilli()
			entry.ModifiedMs = &ms
		}
	}
	return entry
}

// ListConfigFiles lists known config files and files inside data/config.
func ListConfigFiles(dataDir string) ([]InstanceConfigFile, error) {
	files := make([]InstanceConfigFile, 0)
	for _, known := range []string{"cmd_config.json", "mcp_server.json"} {
		path := filepath.Join(dataDir, known)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			files = append(files, configFileEntry(known, path))
		}
	}
	configDir := filepath.Join(dataDir, "config")
	entries, err := os.ReadDir(configDir)
	if err != nil {
		if os.IsNotExist(err) {
			return files, nil
		}
		return nil, apperr.Io("Failed to read config directory: " + err.Error())
	}
	for _, entry := range entries {
		if entry.IsDir() || !isConfigFileName(entry.Name()) {
			continue
		}
		name := "config/" + entry.Name()
		files = append(files, configFileEntry(name, filepath.Join(configDir, entry.Name())))
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return files, nil
}

func validateConfigFileName(name string) error {
	valid := name == "cmd_config.json" || name == "mcp_server.json"
	if !valid && strings.HasPrefix(name, "config/") {
		rest := strings.TrimPrefix(name, "config/")
		valid = !strings.ContainsAny(rest, "/\\:\x00") && !strings.Contains(name, "..") && isConfigFileName(rest)
	}
	if !valid {
		return apperr.Config("Invalid config file name: " + name)
	}
	return nil
}

// ReadConfigFile reads one allow-listed instance config file.
func ReadConfigFile(dataDir, name string) (string, error) {
	if err := validateConfigFileName(name); err != nil {
		return "", err
	}
	path := filepath.Join(dataDir, filepath.FromSlash(name))
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", apperr.New(apperr.CodeConfig, map[string]string{
			"detail":       "Config file does not exist: " + name,
			"missing_file": name,
		})
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return "", apperr.Io("Failed to read config file: " + err.Error())
	}
	return string(content), nil
}

// WriteConfigFile validates and atomically writes an allow-listed config file.
func WriteConfigFile(dataDir, name, content string) error {
	if err := validateConfigFileName(name); err != nil {
		return err
	}
	lower := strings.ToLower(name)
	if strings.HasSuffix(lower, ".json") {
		var parsed any
		if err := json.Unmarshal([]byte(content), &parsed); err != nil {
			return apperr.Config("Invalid JSON content: " + err.Error())
		}
	} else if strings.HasSuffix(lower, ".yaml") || strings.HasSuffix(lower, ".yml") {
		var parsed any
		if err := yaml.Unmarshal([]byte(content), &parsed); err != nil {
			return apperr.Config("Invalid YAML content: " + err.Error())
		}
	}
	dest := filepath.Join(dataDir, filepath.FromSlash(name))
	if info, err := os.Stat(dest); err == nil && info.Mode().IsRegular() {
		if err := lockcheck.EnsureTargetNotLocked([]string{dest}); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return apperr.Io("Failed to create config directory: " + err.Error())
	}
	tempPath, file, err := fsops.CreatePrivateSiblingFile(dest, "part")
	if err != nil {
		return apperr.Io("Failed to write config file: " + err.Error())
	}
	success := false
	defer func() {
		_ = file.Close()
		if !success {
			_ = os.Remove(tempPath)
		}
	}()
	if _, err := file.WriteString(content); err != nil {
		return apperr.Io("Failed to write config file: " + err.Error())
	}
	if err := file.Sync(); err != nil {
		return apperr.Io("Failed to write config file: " + err.Error())
	}
	if err := file.Close(); err != nil {
		return apperr.Io("Failed to write config file: " + err.Error())
	}
	if err := fsops.ReplaceFileAtomically(tempPath, dest); err != nil {
		return apperr.Io(err.Error())
	}
	success = true
	return nil
}
