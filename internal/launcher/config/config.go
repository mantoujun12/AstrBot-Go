// Package config stores the launcher's application config record
// (config.json). Reads fall back to defaults when the record is missing or
// corrupted, writes publish atomically, and the plaintext proxy password
// migrates into the OS credential store on load.
package config

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/secrets"
)

// storeLock serializes all record access, mirroring the previous backend's
// single store lock.
var storeLock sync.Mutex

// Test seams pointing at the path helpers; production uses the paths package.
var (
	configJSONPathFn = paths.ConfigJSONPath
	ensureDataDirsFn = paths.EnsureDataDirs
)

// ThemePreference selects the UI theme.
type ThemePreference string

const (
	ThemeSystem ThemePreference = "system"
	ThemeLight  ThemePreference = "light"
	ThemeDark   ThemePreference = "dark"
)

func validThemePreference(value ThemePreference) bool {
	return value == ThemeSystem || value == ThemeLight || value == ThemeDark
}

// Valid reports whether the value is one of the known tags. Bound save
// methods reject anything else so a garbage argument cannot corrupt the
// record.
func (v ThemePreference) Valid() bool { return validThemePreference(v) }

// TrayStyle selects how the tray icon reacts to a right click.
type TrayStyle string

const (
	TrayStyleNativeMenu TrayStyle = "native_menu"
	TrayStylePanel      TrayStyle = "panel"
)

// UnmarshalJSON keeps a malformed tray style from invalidating the whole
// config record, which would otherwise be reset as corrupted, so unknown
// values degrade to the default style instead.
func (t *TrayStyle) UnmarshalJSON(data []byte) error {
	var value string
	if err := json.Unmarshal(data, &value); err != nil ||
		(value != string(TrayStyleNativeMenu) && value != string(TrayStylePanel)) {
		*t = TrayStylePanel
		return nil
	}
	*t = TrayStyle(value)
	return nil
}

// ReduceMotionPreference opts the UI out of motion effects.
type ReduceMotionPreference string

const (
	ReduceMotionSystem ReduceMotionPreference = "system"
	ReduceMotionOn     ReduceMotionPreference = "on"
	ReduceMotionOff    ReduceMotionPreference = "off"
)

func validReduceMotionPreference(value ReduceMotionPreference) bool {
	return value == ReduceMotionSystem || value == ReduceMotionOn || value == ReduceMotionOff
}

// Valid reports whether the value is one of the known tags.
func (v ReduceMotionPreference) Valid() bool { return validReduceMotionPreference(v) }

// LanguagePreference selects the UI language.
type LanguagePreference string

const (
	LanguageSystem LanguagePreference = "system"
	LanguageZhCN   LanguagePreference = "zh-CN"
	LanguageEnUS   LanguagePreference = "en-US"
	LanguageRuRU   LanguagePreference = "ru-RU"
	LanguageJaJP   LanguagePreference = "ja-JP"
)

func validLanguagePreference(value LanguagePreference) bool {
	return value == LanguageSystem || value == LanguageZhCN ||
		value == LanguageEnUS || value == LanguageRuRU || value == LanguageJaJP
}

// Valid reports whether the value is one of the known tags.
func (v LanguagePreference) Valid() bool { return validLanguagePreference(v) }

// AppConfig is the unified application config record (config.json).
//
// ProxyPassword lives in the OS credential store once migrated (see
// package secrets); the JSON field only carries legacy plaintext that has
// not been migrated yet, or the fallback while no credential store is
// usable.
type AppConfig struct {
	GitHubProxy string `json:"github_proxy"`
	ProxyURL    string `json:"proxy_url"`
	ProxyPort   string `json:"proxy_port"`
	// ProxyUsername is the HTTP proxy login, stored in plaintext like the
	// other non-secret proxy fields.
	ProxyUsername string `json:"proxy_username"`
	// ProxyPassword holds legacy plaintext until the credential store
	// takes over.
	ProxyPassword string `json:"proxy_password,omitempty"`
	// ProxyPasswordCleared suppresses the credential-store lookup after an
	// explicit clear, even if deletion failed.
	ProxyPasswordCleared bool      `json:"proxy_password_cleared,omitempty"`
	PyPIMirror           string    `json:"pypi_mirror"`
	NodejsMirror         string    `json:"nodejs_mirror"`
	NpmRegistry          string    `json:"npm_registry"`
	PythonMirror         string    `json:"python_mirror"`
	UvMirror             string    `json:"uv_mirror"`
	AllowLocalDnsProbe   bool      `json:"allow_local_dns_probe"`
	UseUvForDeps         bool      `json:"use_uv_for_deps"`
	CloseToTray          bool      `json:"close_to_tray"`
	TrayStyle            TrayStyle `json:"tray_style"`
	// TrayPanelHeight is the persisted tray panel height in logical
	// pixels; nil until the panel has reported a height once.
	TrayPanelHeight                *float64 `json:"tray_panel_height"`
	AutostartMinimizeToTray        bool     `json:"autostart_minimize_to_tray"`
	CheckInstanceUpdate            bool     `json:"check_instance_update"`
	CheckComponentUpdate           bool     `json:"check_component_update"`
	AutoCheckLauncherUpdate        bool     `json:"auto_check_launcher_update"`
	AutoUpdateLauncher             bool     `json:"auto_update_launcher"`
	PersistInstanceState           bool     `json:"persist_instance_state"`
	NotificationsEnabled           bool     `json:"notifications_enabled"`
	NotificationAlertsEnabled      bool     `json:"notification_alerts_enabled"`
	NotificationCompletionsEnabled bool     `json:"notification_completions_enabled"`
	IgnoreExternalPath             bool     `json:"ignore_external_path"`
	UseShortInstanceId             bool     `json:"use_short_instance_id"`
	LockCheckExtensionWhitelist    bool     `json:"lock_check_extension_whitelist"`
	CommandPaletteEnabled          bool     `json:"command_palette_enabled"`
	// InstanceSourceEnabled holds discovery toggles per registered
	// instance source; a missing entry means the source is enabled, so
	// only explicit opt-outs are stored.
	InstanceSourceEnabled map[string]bool `json:"instance_source_enabled"`
	// InstanceScanPaths are the roots scanned by the directory-scan
	// discovery source. Empty means the user's home directory is scanned.
	InstanceScanPaths      []string               `json:"instance_scan_paths"`
	ThemePreference        ThemePreference        `json:"theme_preference"`
	LanguagePreference     LanguagePreference     `json:"language_preference"`
	ReduceMotionPreference ReduceMotionPreference `json:"reduce_motion_preference"`
	IgnoredLauncherVersion string                 `json:"ignored_launcher_version"`
}

// DefaultAppConfig mirrors the previous backend's record defaults.
func DefaultAppConfig() AppConfig {
	return AppConfig{
		CloseToTray:                    true,
		TrayStyle:                      TrayStylePanel,
		CheckInstanceUpdate:            true,
		CheckComponentUpdate:           true,
		AutoCheckLauncherUpdate:        true,
		NotificationsEnabled:           true,
		NotificationAlertsEnabled:      true,
		NotificationCompletionsEnabled: true,
		InstanceSourceEnabled:          map[string]bool{},
		InstanceScanPaths:              []string{},
		ThemePreference:                ThemeSystem,
		LanguagePreference:             LanguageSystem,
		ReduceMotionPreference:         ReduceMotionSystem,
	}
}

// UnmarshalJSON applies the record's field defaults for keys that are
// absent on disk, and validates the preference enums: an unknown
// preference value corrupts the record just like in the previous backend,
// so it falls back to the defaults instead of silently resetting the enum.
func (c *AppConfig) UnmarshalJSON(data []byte) error {
	type plain AppConfig
	var value plain
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*c = AppConfig(value)

	var keys map[string]json.RawMessage
	if err := json.Unmarshal(data, &keys); err != nil {
		return err
	}
	if keys == nil {
		// A JSON `null` record is not a config object; treat it as
		// corrupted so it is replaced by the defaults.
		return fmt.Errorf("config record is not a JSON object")
	}
	if _, ok := keys["close_to_tray"]; !ok {
		c.CloseToTray = true
	}
	if _, ok := keys["tray_style"]; !ok {
		c.TrayStyle = TrayStylePanel
	}
	if _, ok := keys["check_instance_update"]; !ok {
		c.CheckInstanceUpdate = true
	}
	if _, ok := keys["check_component_update"]; !ok {
		c.CheckComponentUpdate = true
	}
	if _, ok := keys["auto_check_launcher_update"]; !ok {
		c.AutoCheckLauncherUpdate = true
	}
	if _, ok := keys["notifications_enabled"]; !ok {
		c.NotificationsEnabled = true
	}
	if _, ok := keys["notification_alerts_enabled"]; !ok {
		c.NotificationAlertsEnabled = true
	}
	if _, ok := keys["notification_completions_enabled"]; !ok {
		c.NotificationCompletionsEnabled = true
	}
	if _, ok := keys["instance_source_enabled"]; !ok {
		c.InstanceSourceEnabled = map[string]bool{}
	}
	if _, ok := keys["instance_scan_paths"]; !ok {
		c.InstanceScanPaths = []string{}
	}
	if _, ok := keys["theme_preference"]; !ok {
		c.ThemePreference = ThemeSystem
	}
	if _, ok := keys["language_preference"]; !ok {
		c.LanguagePreference = LanguageSystem
	}
	if _, ok := keys["reduce_motion_preference"]; !ok {
		c.ReduceMotionPreference = ReduceMotionSystem
	}
	if !validThemePreference(c.ThemePreference) ||
		!validLanguagePreference(c.LanguagePreference) ||
		!validReduceMotionPreference(c.ReduceMotionPreference) {
		return fmt.Errorf("invalid preference value in config record")
	}
	return nil
}

// EffectiveProxyPassword resolves the password actually used for the HTTP
// proxy. An explicit clear suppresses the credential-store lookup even
// when deletion failed.
func (c *AppConfig) EffectiveProxyPassword() string {
	if c.ProxyPasswordCleared {
		return ""
	}
	return secrets.ResolveSecret(secrets.ProxyPasswordKey, c.ProxyPassword)
}

// SetProxyPassword moves the password into the credential store and clears
// the plaintext field, keeping the plaintext only when no store is usable.
func (c *AppConfig) SetProxyPassword(password string) {
	c.ProxyPasswordCleared = password == ""
	if c.ProxyPasswordCleared {
		secrets.DeleteSecret(secrets.ProxyPasswordKey)
		c.ProxyPassword = ""
	} else if secrets.StoreSecret(secrets.ProxyPasswordKey, password) {
		c.ProxyPassword = ""
	} else {
		c.ProxyPassword = password
	}
}

// migrateConfigSecrets moves a plaintext proxy password into the OS
// credential store. Cheap after the first run: with no plaintext field
// left, nothing is written. Returns 1 when the password migrated.
func migrateConfigSecrets(config *AppConfig, path string) int {
	if !migrateSecretField(secrets.ProxyPasswordKey, &config.ProxyPassword) {
		return 0
	}
	persistScrubbedRecord(path, config)
	slog.Info("Migrated the proxy password into the OS keychain")
	return 1
}

// migrateSecretField moves one plaintext secret into the credential
// store. The JSON field is scrubbed only after a read-back returns the
// same value, so a credential-store failure never loses the secret.
func migrateSecretField(key string, value *string) bool {
	if *value == "" {
		return false
	}
	if !secrets.StoreSecret(key, *value) {
		// The credential-store problem is already logged once by the
		// secrets package; the plaintext value stays in place.
		return false
	}
	if secrets.GetSecret(key) == *value {
		*value = ""
		return true
	}
	slog.Warn("OS keychain read-back did not match for " + key + "; keeping the plaintext value")
	return false
}

// readConfigRecord reads and parses the config record, falling back to its
// default value when the file is missing or corrupted. usable reports
// whether the on-disk copy could be read and parsed.
func readConfigRecord(path string) (config AppConfig, usable bool, err error) {
	text, exists, err := readJSONText(path)
	if err != nil {
		return DefaultAppConfig(), false, err
	}
	if !exists {
		return DefaultAppConfig(), false, nil
	}
	if err := json.Unmarshal([]byte(text), &config); err != nil {
		slog.Warn("Config record is corrupted JSON, resetting to default value: " + err.Error())
		return DefaultAppConfig(), false, nil
	}
	return config, true, nil
}

// LoadConfig loads the application config, creating the default record on
// first use and migrating the legacy plaintext proxy password.
func LoadConfig() (AppConfig, error) {
	storeLock.Lock()
	defer storeLock.Unlock()

	path, err := configJSONPathFn()
	if err != nil {
		return DefaultAppConfig(), apperr.Io(err.Error())
	}
	config, usable, err := readConfigRecord(path)
	if err != nil {
		return DefaultAppConfig(), apperr.Config(err.Error())
	}
	if !usable {
		return config, writeRecord(path, &config)
	}
	migrateConfigSecrets(&config, path)
	return config, nil
}

// WithConfigMut executes a transactional read-modify-write operation on
// the application config.
func WithConfigMut(fn func(*AppConfig) error) error {
	storeLock.Lock()
	defer storeLock.Unlock()

	path, err := configJSONPathFn()
	if err != nil {
		return apperr.Io(err.Error())
	}
	config, _, err := readConfigRecord(path)
	if err != nil {
		return apperr.Config(err.Error())
	}
	migrateConfigSecrets(&config, path)

	if err := fn(&config); err != nil {
		return err
	}
	return writeRecord(path, &config)
}

// writeRecord publishes a record atomically, mapping failures onto the
// config error contract.
func writeRecord(path string, value any) error {
	if err := writeJSONAtomic(path, value); err != nil {
		return apperr.Config(err.Error())
	}
	return nil
}

// ensureDataDirs makes sure the record directory exists before a write.
func ensureDataDirs() error {
	if err := ensureDataDirsFn(); err != nil {
		return apperr.Io(err.Error())
	}
	return nil
}
