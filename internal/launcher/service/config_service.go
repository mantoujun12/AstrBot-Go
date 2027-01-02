// Package service binds the launcher backend to the Wails runtime as
// services callable from the frontend through generated bindings.
//
// ConfigService implements the configuration operations whose backing
// modules are ported. Operations that depend on the tray stay unbound
// until that subsystem lands, so no bound method silently drops half of
// its contract.
package service

import (
	"context"
	"fmt"
	"log/slog"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/autostart"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/component"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/i18n"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/instance"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/net"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/network"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/proxy"
)

// PreferencesChangedEventName is the cross-window event emitted after an
// appearance preference changes.
const PreferencesChangedEventName = "preferences-changed"

// PreferencesChangedEvent is the payload of the preferences-changed event.
// Appearance preferences are shared by every window (launcher and chat), so
// a save must notify the other windows instead of only the caller.
type PreferencesChangedEvent struct {
	ThemePreference        config.ThemePreference        `json:"theme_preference"`
	LanguagePreference     config.LanguagePreference     `json:"language_preference"`
	ReduceMotionPreference config.ReduceMotionPreference `json:"reduce_motion_preference"`
}

// ConfigService exposes the launcher configuration to the frontend.
type ConfigService struct{}

// ServiceStartup prepares the record stores once at startup, mirroring the
// previous backend's setup: the data directories must exist, both records
// load (creating defaults on first use), and legacy secrets migrate or
// scrub. Store failures are logged and tolerated, like the Rust setup did,
// so a broken record never blocks the window from opening.
func (s *ConfigService) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	if err := paths.EnsureDataDirs(); err != nil {
		return fmt.Errorf("failed to create data directories: %w", err)
	}
	if mode, err := paths.DataDirMode(); err == nil {
		slog.Info("Data directory mode: " + string(mode))
	}
	if _, err := config.LoadConfig(); err != nil {
		slog.Warn("Failed to load the config record at startup: " + err.Error())
	}
	if _, err := config.LoadManifest(); err != nil {
		slog.Warn("Failed to load the manifest record at startup: " + err.Error())
	}
	// Earlier builds stored OpenAPI keys in the manifest; drop them before
	// any instance record is rewritten with the dashboard login fields.
	if _, err := config.ScrubOpenAPIKeys(); err != nil {
		slog.Warn("Failed to remove stored OpenAPI keys: " + err.Error())
	}
	return nil
}

// IsLinux reports whether the launcher runs on Linux; the settings page
// gates platform-specific rows on it.
func (s *ConfigService) IsLinux() bool {
	return runtime.GOOS == "linux"
}

func (s *ConfigService) SaveCloseToTray(closeToTray bool) error {
	return saveConfigFlag(func(config *config.AppConfig) {
		config.CloseToTray = closeToTray
	})
}

func (s *ConfigService) SaveAutostartMinimizeToTray(autostartMinimizeToTray bool) error {
	return saveConfigFlag(func(config *config.AppConfig) {
		config.AutostartMinimizeToTray = autostartMinimizeToTray
	})
}

func (s *ConfigService) SaveCheckInstanceUpdate(checkInstanceUpdate bool) error {
	return saveConfigFlag(func(config *config.AppConfig) {
		config.CheckInstanceUpdate = checkInstanceUpdate
	})
}

func (s *ConfigService) SaveCheckComponentUpdate(checkComponentUpdate bool) error {
	return saveConfigFlag(func(config *config.AppConfig) {
		config.CheckComponentUpdate = checkComponentUpdate
	})
}

func (s *ConfigService) SaveAutoCheckLauncherUpdate(autoCheckLauncherUpdate bool) error {
	return saveConfigFlag(func(config *config.AppConfig) {
		config.AutoCheckLauncherUpdate = autoCheckLauncherUpdate
	})
}

func (s *ConfigService) SaveAutoUpdateLauncher(autoUpdateLauncher bool) error {
	return saveConfigFlag(func(config *config.AppConfig) {
		config.AutoUpdateLauncher = autoUpdateLauncher
	})
}

func (s *ConfigService) SavePersistInstanceState(persistInstanceState bool) error {
	return saveConfigFlag(func(config *config.AppConfig) {
		config.PersistInstanceState = persistInstanceState
	})
}

func (s *ConfigService) SaveNotificationsEnabled(notificationsEnabled bool) error {
	return saveConfigFlag(func(config *config.AppConfig) {
		config.NotificationsEnabled = notificationsEnabled
	})
}

func (s *ConfigService) SaveNotificationAlertsEnabled(notificationAlertsEnabled bool) error {
	return saveConfigFlag(func(config *config.AppConfig) {
		config.NotificationAlertsEnabled = notificationAlertsEnabled
	})
}

func (s *ConfigService) SaveNotificationCompletionsEnabled(notificationCompletionsEnabled bool) error {
	return saveConfigFlag(func(config *config.AppConfig) {
		config.NotificationCompletionsEnabled = notificationCompletionsEnabled
	})
}

func (s *ConfigService) SaveIgnoreExternalPath(ignoreExternalPath bool) error {
	return saveConfigFlag(func(config *config.AppConfig) {
		config.IgnoreExternalPath = ignoreExternalPath
	})
}

func (s *ConfigService) SaveUseShortInstanceId(useShortInstanceId bool) error {
	return saveConfigFlag(func(config *config.AppConfig) {
		config.UseShortInstanceId = useShortInstanceId
	})
}

func (s *ConfigService) SaveLockCheckExtensionWhitelist(lockCheckExtensionWhitelist bool) error {
	return saveConfigFlag(func(config *config.AppConfig) {
		config.LockCheckExtensionWhitelist = lockCheckExtensionWhitelist
	})
}

func (s *ConfigService) SaveCommandPaletteEnabled(commandPaletteEnabled bool) error {
	return saveConfigFlag(func(config *config.AppConfig) {
		config.CommandPaletteEnabled = commandPaletteEnabled
	})
}

func (s *ConfigService) SaveAllowLocalDnsProbe(allowLocalDnsProbe bool) error {
	return saveConfigFlag(func(config *config.AppConfig) {
		config.AllowLocalDnsProbe = allowLocalDnsProbe
	})
}

func (s *ConfigService) SaveIgnoredLauncherVersion(ignoredLauncherVersion string) error {
	return saveConfigFlag(func(config *config.AppConfig) {
		config.IgnoredLauncherVersion = ignoredLauncherVersion
	})
}

func (s *ConfigService) SaveNodejsMirror(nodejsMirror string) error {
	return saveConfigFlag(func(config *config.AppConfig) {
		config.NodejsMirror = nodejsMirror
	})
}

func (s *ConfigService) SaveNpmRegistry(npmRegistry string) error {
	return saveConfigFlag(func(config *config.AppConfig) {
		config.NpmRegistry = npmRegistry
	})
}

func (s *ConfigService) SavePythonMirror(pythonMirror string) error {
	return saveConfigFlag(func(config *config.AppConfig) {
		config.PythonMirror = strings.TrimSpace(pythonMirror)
	})
}

func (s *ConfigService) SaveUvMirror(uvMirror string) error {
	return saveConfigFlag(func(config *config.AppConfig) {
		config.UvMirror = strings.TrimSpace(uvMirror)
	})
}

// SaveThemePreference stores the theme preference and notifies every window
// so the launcher and chat islands switch together.
func (s *ConfigService) SaveThemePreference(themePreference config.ThemePreference) error {
	if !themePreference.Valid() {
		return apperr.Other(fmt.Sprintf("unknown theme preference %q", string(themePreference)))
	}
	if err := saveConfigFlag(func(config *config.AppConfig) {
		config.ThemePreference = themePreference
	}); err != nil {
		return err
	}
	emitPreferencesChanged()
	return nil
}

// SaveReduceMotionPreference stores the motion preference and notifies
// every window.
func (s *ConfigService) SaveReduceMotionPreference(reduceMotionPreference config.ReduceMotionPreference) error {
	if !reduceMotionPreference.Valid() {
		return apperr.Other(fmt.Sprintf("unknown reduce-motion preference %q", string(reduceMotionPreference)))
	}
	if err := saveConfigFlag(func(config *config.AppConfig) {
		config.ReduceMotionPreference = reduceMotionPreference
	}); err != nil {
		return err
	}
	emitPreferencesChanged()
	return nil
}

// SaveUseUvForDeps stores the uv dependency-install toggle; enabling it
// requires the uv component to be installed.
func (s *ConfigService) SaveUseUvForDeps(useUvForDeps bool) error {
	if useUvForDeps && !component.IsUVInstalled() {
		return apperr.Other(i18n.Current().UVRequiredForDeps())
	}
	return saveConfigFlag(func(config *config.AppConfig) {
		config.UseUvForDeps = useUvForDeps
	})
}

// SaveInstanceSourceEnabled persists a discovery source toggle. Only ids of
// registered sources are accepted so the config cannot accumulate entries
// for unknown or retired integrations.
func (s *ConfigService) SaveInstanceSourceEnabled(source string, enabled bool) error {
	source = strings.TrimSpace(source)
	if !instance.IsRegisteredSource(source) {
		return apperr.Other("Unknown instance source: " + source)
	}
	return saveConfigFlag(func(config *config.AppConfig) {
		if enabled {
			delete(config.InstanceSourceEnabled, source)
		} else {
			config.InstanceSourceEnabled[source] = false
		}
	})
}

// SaveInstanceScanPaths validates and stores the directory-scan roots,
// returning the canonicalized paths that were stored.
func (s *ConfigService) SaveInstanceScanPaths(pathsToSave []string) ([]string, error) {
	validated, err := instance.ValidateScanPaths(pathsToSave)
	if err != nil {
		return nil, err
	}
	if err := saveConfigFlag(func(config *config.AppConfig) {
		config.InstanceScanPaths = validated
	}); err != nil {
		return nil, err
	}
	return validated, nil
}

// SaveGitHubProxy stores the GitHub proxy prefix after verifying it can
// actually reach the GitHub API. An empty value means "use github.com
// directly"; testing the default source here would trap users behind an
// unreachable network or a broken mirror they are trying to remove, so
// only custom proxies are tested.
func (s *ConfigService) SaveGitHubProxy(githubProxy string) error {
	githubProxy = strings.TrimSpace(githubProxy)

	if githubProxy != "" {
		apiURL := network.BuildAPIURL(githubProxy)
		if err := net.CheckURL(context.Background(), network.APIClient(), apiURL); err != nil {
			return err
		}
	}

	return saveConfigFlag(func(config *config.AppConfig) {
		config.GitHubProxy = githubProxy
	})
}

// SaveProxy stores the HTTP/SOCKS proxy settings. The submitted value is
// connectivity-tested with a raw client (no system-proxy fallback), then
// the live shared client is rebuilt from the stored configuration so
// every request picks the change up.
func (s *ConfigService) SaveProxy(proxyURL, proxyPort, proxyUsername, proxyPassword string, clearProxyPassword bool) error {
	candidate := proxy.NewFields(proxyURL, proxyPort, proxyUsername, proxyPassword)
	effectivePassword := candidate.Password
	preservePassword := false
	if proxyPassword == "" && !clearProxyPassword {
		stored, err := config.LoadConfig()
		if err != nil {
			return err
		}
		storedFields := proxy.NewFields(stored.ProxyURL, stored.ProxyPort, stored.ProxyUsername, "")
		effectivePassword, preservePassword = resolveProxyPassword(candidate, storedFields, stored.EffectiveProxyPassword(), clearProxyPassword)
	}
	fields := proxy.NewFields(proxyURL, proxyPort, proxyUsername, effectivePassword)

	// Use a raw client (no system-proxy fallback) purely for the
	// connectivity test.
	configured, err := proxy.BuildSingleURLProxySettings(proxy.SourceAppConfig, fields, proxy.DefaultNoProxyValue)
	if err != nil {
		return err
	}
	testClient, err := net.BuildHTTPClientWithProxy(configured)
	if err != nil {
		return err
	}
	if fields.URL != "" {
		cloudflareErr := net.CheckURL(context.Background(), testClient, "https://cloudflare.com/cdn-cgi/trace")
		baiduErr := net.CheckURL(context.Background(), testClient, "https://baidu.com")
		if cloudflareErr != nil && baiduErr != nil {
			return apperr.Network(i18n.Current().ProxyTestFailed())
		}
	}

	var nextClient *net.Client
	if err := config.WithConfigMut(func(cfg *config.AppConfig) error {
		cfg.ProxyURL = fields.URL
		cfg.ProxyPort = fields.Port
		cfg.ProxyUsername = fields.Username
		// A blank write-only field keeps the existing password state
		// unless the user explicitly asks to clear it.
		if !preservePassword {
			cfg.SetProxyPassword(fields.Password)
		}
		built, buildErr := network.BuildHTTPClientFromConfig(cfg)
		if buildErr != nil {
			return buildErr
		}
		nextClient = built
		return nil
	}); err != nil {
		return err
	}
	network.ReplaceAPIClient(nextClient)
	return nil
}

// SavePypiMirror stores the PyPI mirror after verifying the resolved
// simple index is reachable. An empty value means "use pypi.org directly";
// testing the default source would block users from removing a mirror
// they can no longer reach.
func (s *ConfigService) SavePypiMirror(pypiMirror string) error {
	trimmed := strings.TrimSpace(pypiMirror)

	normalizedForSave := ""
	if trimmed != "" {
		normalized := network.NormalizeDefaultIndex(trimmed)
		probeURL := normalized + "/"
		if err := net.CheckURL(context.Background(), network.APIClient(), probeURL); err != nil {
			return err
		}
		normalizedForSave = normalized
	}

	return saveConfigFlag(func(config *config.AppConfig) {
		config.PyPIMirror = normalizedForSave
	})
}

// saveConfigFlag executes one transactional field assignment on the config
// record.
func saveConfigFlag(assign func(*config.AppConfig)) error {
	return config.WithConfigMut(func(config *config.AppConfig) error {
		assign(config)
		return nil
	})
}

// emitPreferencesChanged publishes the appearance preferences after a save,
// re-reading the record so the payload always matches what is stored.
func emitPreferencesChanged() {
	stored, err := config.LoadConfig()
	if err != nil {
		slog.Warn("Failed to load config for preferences-changed event: " + err.Error())
		return
	}
	app := application.Get()
	if app == nil {
		slog.Warn("Cannot emit preferences-changed without a running application")
		return
	}
	app.Event.Emit(PreferencesChangedEventName, PreferencesChangedEvent{
		ThemePreference:        stored.ThemePreference,
		LanguagePreference:     stored.LanguagePreference,
		ReduceMotionPreference: stored.ReduceMotionPreference,
	})
}

// SaveTrayStyle persists the tray interaction style.
func (s *ConfigService) SaveTrayStyle(trayStyle string) error {
	if trayStyle != string(config.TrayStyleNativeMenu) && trayStyle != string(config.TrayStylePanel) {
		return apperr.Config("invalid tray style: " + trayStyle)
	}
	return config.WithConfigMut(func(cfg *config.AppConfig) error {
		cfg.TrayStyle = config.TrayStyle(trayStyle)
		return nil
	})
}

// SaveLanguagePreference persists the UI language preference and broadcasts it.
func (s *ConfigService) SaveLanguagePreference(languagePreference string) error {
	value := config.LanguagePreference(languagePreference)
	if !value.Valid() {
		return apperr.Config("invalid language preference: " + languagePreference)
	}
	if err := config.WithConfigMut(func(cfg *config.AppConfig) error {
		cfg.LanguagePreference = value
		return nil
	}); err != nil {
		return err
	}
	emitPreferencesChanged()
	return nil
}

// IsAutostartEnabled reports whether the launcher registers itself at login.
func (s *ConfigService) IsAutostartEnabled() (bool, error) { return autostart.Enabled() }

// EnableAutostart registers the launcher at login.
func (s *ConfigService) EnableAutostart() error { return autostart.Enable() }

// DisableAutostart removes the login registration.
func (s *ConfigService) DisableAutostart() error { return autostart.Disable() }
