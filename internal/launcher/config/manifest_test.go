package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/secrets"
)

// redirectManifestStore points the manifest record path at a temporary
// directory.
func redirectManifestStore(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "manifest.json")
	previousPath, previousDirs := manifestJSONPathFn, ensureDataDirsFn
	manifestJSONPathFn = func() (string, error) { return path, nil }
	ensureDataDirsFn = func() error { return os.MkdirAll(dir, 0o755) }
	t.Cleanup(func() {
		manifestJSONPathFn, ensureDataDirsFn = previousPath, previousDirs
	})
	return path
}

func TestManifestWrittenBeforeAutoRestartFieldsStillLoads(t *testing.T) {
	resetBackend(t)
	var manifest AppManifest
	record := `{"instances":{"id":{"name":"main","version":"v4.29.4"}},"installed_versions":[{"version":"v4.29.4","zip_path":"C:\\versions\\v4.29.4.zip"}],"tracked_instances_snapshot":[]}`
	if err := json.Unmarshal([]byte(record), &manifest); err != nil {
		t.Fatalf("manifest saved by an older build must keep its instances: %v", err)
	}
	instance, ok := manifest.Instances["id"]
	if !ok {
		t.Fatal("manifest saved by an older build must keep its instances")
	}
	if instance.AutoRestartEnabled {
		t.Error("auto_restart_enabled must default to false")
	}
	if instance.AutoRestartMaxRetries != 3 {
		t.Errorf("auto_restart_max_retries = %d, want 3", instance.AutoRestartMaxRetries)
	}
	if !instance.AutoRestartNotify {
		t.Error("auto_restart_notify must default to true")
	}
	if !instance.ResourceAlertEnabled {
		t.Error("resource_alert_enabled must default to true")
	}
	if !instance.CheckUpdateEnabled {
		t.Error("check_update_enabled must default to true")
	}
	if instance.Host != DefaultInstanceHost {
		t.Errorf("host = %q, want %q", instance.Host, DefaultInstanceHost)
	}
	if instance.ResourceAlertCPUPercent != nil || instance.ResourceAlertMemoryBytes != nil || instance.ResourceAlertDiskBytes != nil {
		t.Error("unset resource alert thresholds must stay nil")
	}
}

func TestManifestWithNullInstancesGetsAnAssignableMap(t *testing.T) {
	var manifest AppManifest
	record := `{"instances":null,"installed_versions":[],"tracked_instances_snapshot":[]}`
	if err := json.Unmarshal([]byte(record), &manifest); err != nil {
		t.Fatalf("manifest with null instances must load: %v", err)
	}
	if manifest.Instances == nil {
		t.Fatal("instances map must be initialized when the record has null")
	}
	manifest.Instances["x"] = InstanceConfig{Name: "main", Version: "v4.29.4"}
	if _, ok := manifest.Instances["x"]; !ok {
		t.Fatal("assigning to the initialized instances map failed")
	}
}

func TestInstanceRecordRequiresNameAndVersion(t *testing.T) {
	resetBackend(t)
	for _, record := range []string{
		`{"name":"main"}`,
		`{"version":"v4.29.4"}`,
		`{"name":null,"version":"v4.29.4"}`,
	} {
		var instance InstanceConfig
		if err := json.Unmarshal([]byte(record), &instance); err == nil {
			t.Errorf("record %s should be rejected as corrupted", record)
		}
	}
}

func TestOpenAPIKeyScrubRemovesStaleSecretsAndKeepsOtherFields(t *testing.T) {
	resetBackend(t)
	path := redirectManifestStore(t)
	writeRecordFile(t, path, `{"instances":{
        "a":{"name":"main","version":"v4.29.4","openapi_key":"abk_a","dashboard_username":"admin"},
        "b":{"name":"alt","version":"v4.30.0","openapi_key":"abk_b","dashboard_password":"p"}
    },"installed_versions":[],"tracked_instances_snapshot":["a"]}`)

	scrubbed, err := scrubOpenAPIKeysAt(path)
	if err != nil {
		t.Fatal(err)
	}
	if scrubbed != 2 {
		t.Fatalf("scrubbed = %d, want 2", scrubbed)
	}

	var rewritten map[string]any
	if err := json.Unmarshal([]byte(readRecordFile(t, path)), &rewritten); err != nil {
		t.Fatalf("rewritten manifest is not valid JSON: %v", err)
	}
	instances, ok := rewritten["instances"].(map[string]any)
	if !ok {
		t.Fatal("instances missing after the scrub")
	}
	for id, instance := range instances {
		record, _ := instance.(map[string]any)
		if _, present := record["openapi_key"]; present {
			t.Errorf("stale key survived on instance %s", id)
		}
	}
	instanceA := instances["a"].(map[string]any)
	if instanceA["name"] != "main" || instanceA["dashboard_username"] != "admin" {
		t.Errorf("instance a lost its fields: %v", instanceA)
	}
	instanceB := instances["b"].(map[string]any)
	if instanceB["dashboard_password"] != "p" {
		t.Errorf("instance b lost its password: %v", instanceB)
	}
	snapshot, ok := rewritten["tracked_instances_snapshot"].([]any)
	if !ok || len(snapshot) != 1 || snapshot[0] != "a" {
		t.Errorf("tracked snapshot not preserved: %v", rewritten["tracked_instances_snapshot"])
	}
}

func TestOpenAPIKeyScrubLeavesCleanManifestsUntouched(t *testing.T) {
	resetBackend(t)
	path := redirectManifestStore(t)
	original := `{"instances":{"a":{"name":"main","version":"v4.29.4"}}}`
	writeRecordFile(t, path, original)

	scrubbed, err := scrubOpenAPIKeysAt(path)
	if err != nil {
		t.Fatal(err)
	}
	if scrubbed != 0 {
		t.Fatalf("scrubbed = %d, want 0", scrubbed)
	}
	if text := readRecordFile(t, path); text != original {
		t.Errorf("clean manifest was rewritten:\n%s", text)
	}
}

func TestManifestPasswordsMigrateIntoTheKeychain(t *testing.T) {
	backend := resetBackend(t)
	path := redirectManifestStore(t)
	writeRecordFile(t, path, `{"instances":{
        "a":{"name":"main","version":"v4.29.4","dashboard_username":"admin","dashboard_password":"pw-a"},
        "b":{"name":"alt","version":"v4.30.0","dashboard_password":"pw-b"},
        "c":{"name":"clean","version":"v4.30.0"}
    },"installed_versions":[],"tracked_instances_snapshot":[]}`)

	var manifest AppManifest
	if err := json.Unmarshal([]byte(readRecordFile(t, path)), &manifest); err != nil {
		t.Fatal(err)
	}
	if migrated := migrateManifestSecrets(&manifest, path); migrated != 2 {
		t.Fatalf("migrated = %d, want 2", migrated)
	}
	for id, instance := range manifest.Instances {
		if instance.DashboardPassword != "" {
			t.Errorf("instance %s kept its plaintext password", id)
		}
	}
	if got := backend.entries[secrets.InstanceDashboardPasswordKey("a")]; got != "pw-a" {
		t.Errorf("keychain value for a = %q", got)
	}
	if got := backend.entries[secrets.InstanceDashboardPasswordKey("b")]; got != "pw-b" {
		t.Errorf("keychain value for b = %q", got)
	}
	if _, present := backend.entries[secrets.InstanceDashboardPasswordKey("c")]; present {
		t.Error("a clean instance must not create a keychain entry")
	}

	var onDisk AppManifest
	if err := json.Unmarshal([]byte(readRecordFile(t, path)), &onDisk); err != nil {
		t.Fatal(err)
	}
	for id, instance := range onDisk.Instances {
		if instance.DashboardPassword != "" {
			t.Errorf("instance %s kept its plaintext on disk", id)
		}
	}
	if onDisk.Instances["a"].DashboardUsername != "admin" {
		t.Error("the dashboard username must survive the scrub")
	}

	// Idempotent: a second run migrates nothing and writes nothing.
	before := readRecordFile(t, path)
	if migrated := migrateManifestSecrets(&manifest, path); migrated != 0 {
		t.Errorf("second migration = %d, want 0", migrated)
	}
	if text := readRecordFile(t, path); text != before {
		t.Error("an idempotent migration rewrote the record")
	}
}

func TestLoadManifestCreatesTheDefaultRecord(t *testing.T) {
	resetBackend(t)
	path := redirectManifestStore(t)

	manifest, err := LoadManifest()
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Instances == nil || manifest.InstalledVersions == nil || manifest.TrackedInstancesSnapshot == nil {
		t.Errorf("default manifest has nil containers: %+v", manifest)
	}

	var onDisk map[string]any
	if err := json.Unmarshal([]byte(readRecordFile(t, path)), &onDisk); err != nil {
		t.Fatalf("default record is not valid JSON: %v", err)
	}
	for _, key := range []string{"instances", "installed_versions", "tracked_instances_snapshot"} {
		value, present := onDisk[key]
		if !present {
			t.Errorf("%s missing from the written record", key)
		} else if value == nil {
			t.Errorf("%s was written as null", key)
		}
	}
}

func TestWithManifestMutPersistsTheChange(t *testing.T) {
	resetBackend(t)
	path := redirectManifestStore(t)

	if err := WithManifestMut(func(manifest *AppManifest) error {
		manifest.TrackedInstancesSnapshot = []string{"a", "b"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	reloaded, err := LoadManifest()
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.TrackedInstancesSnapshot) != 2 || reloaded.TrackedInstancesSnapshot[0] != "a" {
		t.Errorf("tracked snapshot = %v", reloaded.TrackedInstancesSnapshot)
	}
	if text := readRecordFile(t, path); !strings.Contains(text, "\"a\"") {
		t.Error("the record on disk does not carry the persisted value")
	}
}

func TestScrubOpenAPIKeysThroughTheBoundPath(t *testing.T) {
	resetBackend(t)
	redirectManifestStore(t)

	scrubbed, err := ScrubOpenAPIKeys()
	if err != nil {
		t.Fatal(err)
	}
	// No manifest on disk yet: nothing to scrub, no error.
	if scrubbed != 0 {
		t.Errorf("scrubbed = %d, want 0", scrubbed)
	}
}
