package config

import (
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/secrets"
)

// manifestJSONPathFn is the seam for the manifest record path; production
// uses the paths package.
var manifestJSONPathFn = paths.ManifestJSONPath

// DefaultInstanceHost is the host instances listen on unless a record says
// otherwise.
const DefaultInstanceHost = "127.0.0.1"

// InstalledVersion is one downloaded release kept in the versions store.
type InstalledVersion struct {
	Version string `json:"version"`
	ZipPath string `json:"zip_path"`
}

// InstanceConfig is one tracked launcher instance in the manifest.
//
// DashboardUsername is exchanged for a JWT on demand and never reaches the
// webview. DashboardPassword lives in the OS credential store once
// migrated (see package secrets); the JSON field only carries legacy
// plaintext that has not been migrated yet, or the fallback while no
// credential store is usable.
type InstanceConfig struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Host    string `json:"host"`
	Port    uint16 `json:"port"`
	// CreatedAt is the ISO timestamp recorded when the instance was added.
	CreatedAt          string `json:"created_at"`
	CheckUpdateEnabled bool   `json:"check_update_enabled"`
	// ResourceAlertCPUPercent is nil ("not customised yet"), filled from
	// the alert defaults.
	ResourceAlertCPUPercent  *float32 `json:"resource_alert_cpu_percent"`
	ResourceAlertMemoryBytes *uint64  `json:"resource_alert_memory_bytes"`
	ResourceAlertDiskBytes   *uint64  `json:"resource_alert_disk_bytes"`
	ResourceAlertEnabled     bool     `json:"resource_alert_enabled"`
	AutoRestartEnabled       bool     `json:"auto_restart_enabled"`
	AutoRestartMaxRetries    uint32   `json:"auto_restart_max_retries"`
	AutoRestartNotify        bool     `json:"auto_restart_notify"`
	DashboardUsername        string   `json:"dashboard_username"`
	DashboardPassword        string   `json:"dashboard_password"`
}

// UnmarshalJSON applies the record defaults for keys that are absent on
// disk; name and version stay required so a truncated record is treated as
// corrupted instead of silently replacing them with empty strings.
func (i *InstanceConfig) UnmarshalJSON(data []byte) error {
	type plain InstanceConfig
	var value plain
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*i = InstanceConfig(value)

	var keys map[string]json.RawMessage
	if err := json.Unmarshal(data, &keys); err != nil {
		return err
	}
	if _, ok := keys["name"]; !ok || string(keys["name"]) == "null" {
		return fmt.Errorf("instance record is missing its name")
	}
	if _, ok := keys["version"]; !ok || string(keys["version"]) == "null" {
		return fmt.Errorf("instance record is missing its version")
	}
	if raw, ok := keys["host"]; ok && string(raw) == "null" {
		return fmt.Errorf("instance record has a null host")
	}
	if _, ok := keys["host"]; !ok {
		i.Host = DefaultInstanceHost
	}
	if _, ok := keys["check_update_enabled"]; !ok {
		i.CheckUpdateEnabled = true
	}
	if _, ok := keys["resource_alert_enabled"]; !ok {
		i.ResourceAlertEnabled = true
	}
	if _, ok := keys["auto_restart_max_retries"]; !ok {
		i.AutoRestartMaxRetries = 3
	}
	if _, ok := keys["auto_restart_notify"]; !ok {
		i.AutoRestartNotify = true
	}
	return nil
}

// AppManifest is the unified application manifest record (manifest.json).
type AppManifest struct {
	// Instances maps instance ids to their records.
	Instances map[string]InstanceConfig `json:"instances"`
	// InstalledVersions lists the release zips kept in the versions store.
	InstalledVersions []InstalledVersion `json:"installed_versions"`
	// TrackedInstancesSnapshot remembers which instances the launcher was
	// managing, for startup restore and list reconciliation.
	TrackedInstancesSnapshot []string `json:"tracked_instances_snapshot"`
}

// DefaultAppManifest returns an empty manifest with initialized containers,
// matching how the previous backend serializes a fresh record.
func DefaultAppManifest() AppManifest {
	return AppManifest{
		Instances:                map[string]InstanceConfig{},
		InstalledVersions:        []InstalledVersion{},
		TrackedInstancesSnapshot: []string{},
	}
}

// UnmarshalJSON keeps the container fields non-nil when the record omits
// them, so a loaded manifest always has usable maps and slices.
func (m *AppManifest) UnmarshalJSON(data []byte) error {
	type plain AppManifest
	var value plain
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*m = AppManifest(value)

	var keys map[string]json.RawMessage
	if err := json.Unmarshal(data, &keys); err != nil {
		return err
	}
	if keys == nil {
		// A JSON `null` record is not a manifest object; treat it as
		// corrupted so it is replaced by the defaults.
		return fmt.Errorf("manifest record is not a JSON object")
	}
	if _, ok := keys["instances"]; !ok {
		m.Instances = map[string]InstanceConfig{}
	}
	if _, ok := keys["installed_versions"]; !ok {
		m.InstalledVersions = []InstalledVersion{}
	}
	if _, ok := keys["tracked_instances_snapshot"]; !ok {
		m.TrackedInstancesSnapshot = []string{}
	}
	return nil
}

// migrateManifestSecrets moves plaintext per-instance dashboard passwords
// into the OS credential store, keyed by instance id. Idempotent and cheap
// once done. Returns how many passwords migrated.
func migrateManifestSecrets(manifest *AppManifest, path string) int {
	migrated := 0
	for id, instance := range manifest.Instances {
		key := secrets.InstanceDashboardPasswordKey(id)
		if migrateSecretField(key, &instance.DashboardPassword) {
			manifest.Instances[id] = instance
			migrated++
		}
	}
	if migrated > 0 {
		persistScrubbedRecord(path, manifest)
		slog.Info(fmt.Sprintf("Migrated %d dashboard password(s) into the OS keychain", migrated))
	}
	return migrated
}

// readManifestRecord reads and parses the manifest record, falling back to
// its default value when the file is missing or corrupted. usable reports
// whether the on-disk copy could be read and parsed.
func readManifestRecord(path string) (manifest AppManifest, usable bool, err error) {
	text, exists, err := readJSONText(path)
	if err != nil {
		return DefaultAppManifest(), false, err
	}
	if !exists {
		return DefaultAppManifest(), false, nil
	}
	if err := json.Unmarshal([]byte(text), &manifest); err != nil {
		slog.Warn("Manifest record is corrupted JSON, resetting to default value: " + err.Error())
		return DefaultAppManifest(), false, nil
	}
	return manifest, true, nil
}

// LoadManifest loads the application manifest, creating the default record
// on first use and migrating legacy plaintext dashboard passwords.
func LoadManifest() (AppManifest, error) {
	storeLock.Lock()
	defer storeLock.Unlock()

	path, err := manifestJSONPathFn()
	if err != nil {
		return DefaultAppManifest(), apperr.Io(err.Error())
	}
	manifest, usable, err := readManifestRecord(path)
	if err != nil {
		return DefaultAppManifest(), apperr.Config(err.Error())
	}
	if !usable {
		return manifest, writeRecord(path, &manifest)
	}
	migrateManifestSecrets(&manifest, path)
	return manifest, nil
}

// WithManifestMut executes a transactional read-modify-write operation on
// the application manifest.
func WithManifestMut(fn func(*AppManifest) error) error {
	storeLock.Lock()
	defer storeLock.Unlock()

	path, err := manifestJSONPathFn()
	if err != nil {
		return apperr.Io(err.Error())
	}
	manifest, _, err := readManifestRecord(path)
	if err != nil {
		return apperr.Config(err.Error())
	}
	migrateManifestSecrets(&manifest, path)

	if err := fn(&manifest); err != nil {
		return err
	}
	return writeRecord(path, &manifest)
}

// ScrubOpenAPIKeys deletes every `openapi_key` field left under
// `instances` by builds that authenticated with an API key. The values are
// never read or logged; the rewrite happens only when at least one stale
// field was found. Returns how many instance records carried a stale key.
func ScrubOpenAPIKeys() (int, error) {
	storeLock.Lock()
	defer storeLock.Unlock()

	path, err := manifestJSONPathFn()
	if err != nil {
		return 0, apperr.Io(err.Error())
	}
	return scrubOpenAPIKeysAt(path)
}

// scrubOpenAPIKeysAt rewrites the manifest from its raw JSON so unknown
// fields survive the scrub untouched.
func scrubOpenAPIKeysAt(path string) (int, error) {
	text, exists, err := readJSONText(path)
	if err != nil {
		return 0, apperr.Config(err.Error())
	}
	if !exists {
		return 0, nil
	}

	var value map[string]any
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		slog.Warn("Manifest record is not valid JSON, skipping the OpenAPI key scrub: " + err.Error())
		return 0, nil
	}

	scrubbed := 0
	if instances, ok := value["instances"].(map[string]any); ok {
		for _, instance := range instances {
			record, ok := instance.(map[string]any)
			if !ok {
				continue
			}
			if _, present := record["openapi_key"]; present {
				delete(record, "openapi_key")
				scrubbed++
			}
		}
	}

	if scrubbed > 0 {
		if err := writeJSONAtomic(path, value); err != nil {
			return scrubbed, apperr.Config(err.Error())
		}
		slog.Info(fmt.Sprintf("Removed stored OpenAPI keys from %d instance record(s)", scrubbed))
	}
	return scrubbed, nil
}
