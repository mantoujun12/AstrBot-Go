package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/secrets"
)

// memoryBackend is an in-memory credential store with injectable failures
// so no test ever touches the OS store.
type memoryBackend struct {
	entries map[string]string
	failAll bool
}

func (m *memoryBackend) Get(key string) (string, bool, error) {
	if m.failAll {
		return "", false, mockFailure{}
	}
	value, found := m.entries[key]
	return value, found, nil
}

func (m *memoryBackend) Set(key, value string) error {
	if m.failAll {
		return mockFailure{}
	}
	if m.entries == nil {
		m.entries = map[string]string{}
	}
	m.entries[key] = value
	return nil
}

func (m *memoryBackend) Delete(key string) error {
	if m.failAll {
		return mockFailure{}
	}
	delete(m.entries, key)
	return nil
}

type mockFailure struct{}

func (mockFailure) Error() string { return "simulated keychain failure" }

var sharedBackend = &memoryBackend{entries: map[string]string{}}

func TestMain(m *testing.M) {
	secrets.RegisterBackend(sharedBackend)
	os.Exit(m.Run())
}

// resetBackend installs a clean credential store for one test.
func resetBackend(t *testing.T) *memoryBackend {
	t.Helper()
	sharedBackend.entries = map[string]string{}
	sharedBackend.failAll = false
	return sharedBackend
}

// redirectStore points the record paths at a temporary directory.
func redirectStore(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	previousPath, previousDirs := configJSONPathFn, ensureDataDirsFn
	configJSONPathFn = func() (string, error) { return path, nil }
	ensureDataDirsFn = func() error { return os.MkdirAll(dir, 0o755) }
	t.Cleanup(func() {
		configJSONPathFn, ensureDataDirsFn = previousPath, previousDirs
	})
	return path
}

func writeRecordFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readRecordFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestLoadCreatesTheDefaultRecord(t *testing.T) {
	resetBackend(t)
	path := redirectStore(t)

	config, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if !config.CloseToTray {
		t.Error("close_to_tray default should be true")
	}
	if config.TrayStyle != TrayStylePanel {
		t.Errorf("tray_style default = %q", config.TrayStyle)
	}
	if config.ThemePreference != ThemeSystem {
		t.Errorf("theme default = %q", config.ThemePreference)
	}
	if !config.CheckInstanceUpdate || !config.CheckComponentUpdate ||
		!config.AutoCheckLauncherUpdate || !config.NotificationsEnabled ||
		!config.NotificationAlertsEnabled || !config.NotificationCompletionsEnabled {
		t.Error("a defaulted boolean flag was not applied")
	}
	if config.AutoUpdateLauncher || config.PersistInstanceState {
		t.Error("an opt-in flag must default to false")
	}

	text := readRecordFile(t, path)
	var onDisk map[string]any
	if err := json.Unmarshal([]byte(text), &onDisk); err != nil {
		t.Fatalf("default record is not valid JSON: %v", err)
	}
	if onDisk["close_to_tray"] != true {
		t.Errorf("written close_to_tray = %v", onDisk["close_to_tray"])
	}
	if _, present := onDisk["proxy_password"]; present {
		t.Error("an empty secret field must not be written")
	}
	if _, present := onDisk["proxy_password_cleared"]; present {
		t.Error("a false cleared marker must not be written")
	}
	if _, err := os.Stat(tempPathFor(path)); !os.IsNotExist(err) {
		t.Error("the staging file must not remain after publishing")
	}
}

func TestCorruptedRecordFallsBackToDefaults(t *testing.T) {
	resetBackend(t)
	path := redirectStore(t)
	writeRecordFile(t, path, "not json at all")

	config, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if !config.CloseToTray {
		t.Error("corrupted record should reset to defaults")
	}
	// The corrupted copy is replaced by the defaults so the next load is
	// clean again.
	var onDisk map[string]any
	if err := json.Unmarshal([]byte(readRecordFile(t, path)), &onDisk); err != nil {
		t.Fatalf("record was not rewritten as valid JSON: %v", err)
	}
}

func TestNullRecordFallsBackToDefaults(t *testing.T) {
	resetBackend(t)
	path := redirectStore(t)
	writeRecordFile(t, path, "null")

	if config, err := LoadConfig(); err != nil || !config.CloseToTray {
		t.Fatalf("null record should reset to defaults (err=%v, config=%+v)", err, config)
	}
}

func TestMissingFieldsFallBackToRecordDefaults(t *testing.T) {
	resetBackend(t)
	path := redirectStore(t)
	writeRecordFile(t, path, `{"github_proxy":"mirror.example","theme_preference":"dark"}`)

	config, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if config.GitHubProxy != "mirror.example" {
		t.Errorf("github_proxy = %q", config.GitHubProxy)
	}
	if config.ThemePreference != ThemeDark {
		t.Errorf("theme_preference = %q", config.ThemePreference)
	}
	if !config.CloseToTray {
		t.Error("close_to_tray default should apply for a missing key")
	}
}

func TestLenientTrayStyle(t *testing.T) {
	resetBackend(t)
	path := redirectStore(t)

	for _, record := range []struct {
		raw  string
		want TrayStyle
	}{
		{`{"tray_style":"native_menu"}`, TrayStyleNativeMenu},
		{`{"tray_style":"panel"}`, TrayStylePanel},
		{`{"tray_style":"bogus"}`, TrayStylePanel},
		{`{"tray_style":3}`, TrayStylePanel},
		{`{"tray_style":null}`, TrayStylePanel},
	} {
		writeRecordFile(t, path, record.raw)
		config, err := LoadConfig()
		if err != nil {
			t.Fatalf("LoadConfig(%s) failed: %v", record.raw, err)
		}
		if config.TrayStyle != record.want {
			t.Errorf("LoadConfig(%s).TrayStyle = %q, want %q", record.raw, config.TrayStyle, record.want)
		}
	}
}

func TestUnknownPreferenceResetsTheRecord(t *testing.T) {
	resetBackend(t)
	path := redirectStore(t)

	for _, record := range []string{
		`{"theme_preference":"neon"}`,
		`{"language_preference":"klingon"}`,
		`{"reduce_motion_preference":"sometimes"}`,
	} {
		writeRecordFile(t, path, record)
		config, err := LoadConfig()
		if err != nil {
			t.Fatalf("LoadConfig(%s) failed: %v", record, err)
		}
		if config.ThemePreference != ThemeSystem ||
			config.LanguagePreference != LanguageSystem ||
			config.ReduceMotionPreference != ReduceMotionSystem {
			t.Errorf("LoadConfig(%s) kept unknown preferences: %+v", record, config)
		}
	}
}

func TestWithConfigMutPersistsTheChange(t *testing.T) {
	resetBackend(t)
	path := redirectStore(t)

	if err := WithConfigMut(func(config *AppConfig) error {
		config.PythonMirror = "mirror.example/pypi"
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	reloaded, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.PythonMirror != "mirror.example/pypi" {
		t.Errorf("python_mirror = %q, want the persisted value", reloaded.PythonMirror)
	}
	if text := readRecordFile(t, path); !containsString(text, "mirror.example/pypi") {
		t.Error("the record on disk does not carry the persisted value")
	}
}

func TestWithConfigMutPropagatesMutationErrors(t *testing.T) {
	resetBackend(t)
	redirectStore(t)

	sentinel := errString("rejected")
	err := WithConfigMut(func(config *AppConfig) error { return sentinel })
	if err != sentinel {
		t.Errorf("WithConfigMut returned %v, want the mutation error untouched", err)
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func TestProxyPasswordMigratesIntoTheCredentialStore(t *testing.T) {
	backend := resetBackend(t)
	path := redirectStore(t)
	writeRecordFile(t, path, `{"proxy_password":"legacy-secret"}`)

	config, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if config.ProxyPassword != "" {
		t.Errorf("plaintext proxy password was not scrubbed: %q", config.ProxyPassword)
	}
	if got := backend.entries[secrets.ProxyPasswordKey]; got != "legacy-secret" {
		t.Errorf("credential store value = %q", got)
	}
	if text := readRecordFile(t, path); containsString(text, "legacy-secret") {
		t.Error("the scrubbed record still contains the secret")
	}
}

func TestProxyPasswordStaysPlaintextWhenTheStoreFails(t *testing.T) {
	backend := resetBackend(t)
	backend.failAll = true
	path := redirectStore(t)
	writeRecordFile(t, path, `{"proxy_password":"legacy-secret"}`)

	config, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if config.ProxyPassword != "legacy-secret" {
		t.Errorf("plaintext password was lost although the store is unusable: %q", config.ProxyPassword)
	}
	if text := readRecordFile(t, path); !containsString(text, "legacy-secret") {
		t.Error("the secret must remain on disk when migration cannot proceed")
	}
}

func TestSetProxyPasswordFlows(t *testing.T) {
	backend := resetBackend(t)
	redirectStore(t)

	config := DefaultAppConfig()

	// A usable store takes over the secret and clears the plaintext.
	config.SetProxyPassword("hunter2")
	if config.ProxyPassword != "" || config.ProxyPasswordCleared {
		t.Errorf("plaintext=%q cleared=%v after a successful store", config.ProxyPassword, config.ProxyPasswordCleared)
	}
	if got := backend.entries[secrets.ProxyPasswordKey]; got != "hunter2" {
		t.Errorf("stored value = %q", got)
	}

	// An explicit clear deletes the secret and suppresses future lookups.
	config.SetProxyPassword("")
	if !config.ProxyPasswordCleared {
		t.Error("clearing must set the cleared marker")
	}
	if _, present := backend.entries[secrets.ProxyPasswordKey]; present {
		t.Error("clearing must delete the stored secret")
	}
	if got := config.EffectiveProxyPassword(); got != "" {
		t.Errorf("effective password after clear = %q, want empty", got)
	}

	// A broken store keeps the plaintext as the fallback.
	backend.failAll = true
	config.SetProxyPassword("fallback")
	if config.ProxyPassword != "fallback" {
		t.Errorf("plaintext fallback = %q", config.ProxyPassword)
	}
	if got := config.EffectiveProxyPassword(); got != "fallback" {
		t.Errorf("effective password = %q, want the plaintext fallback", got)
	}
}

func containsString(haystack, needle string) bool {
	return strings.Contains(haystack, needle)
}
