package proxy

import (
	"errors"
	"testing"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
)

func settingsFields(t *testing.T, rawURL string) (*Settings, error) {
	t.Helper()
	return BuildSingleURLProxySettings(SourceAppConfig, NewFields(rawURL, "", "", ""), DefaultNoProxyValue)
}

func TestSchemeKindAndNormalizationCoverFamilies(t *testing.T) {
	if kind, ok := SchemeKindFromScheme("HTTPS"); !ok || kind != SchemeHTTPFamily {
		t.Errorf("HTTPS classified as %v (ok=%v)", kind, ok)
	}
	if kind, ok := SchemeKindFromScheme("socks5h"); !ok || kind != SchemeSocksFamily {
		t.Errorf("socks5h classified as %v (ok=%v)", kind, ok)
	}
	if _, ok := SchemeKindFromScheme("ftp"); ok {
		t.Error("ftp must not be a supported proxy scheme")
	}

	normalized, scheme, ok := NormalizeProxyURLWithScheme("127.0.0.1:7890", "http")
	if !ok {
		t.Fatal("expected a normalized proxy url")
	}
	if normalized != "http://127.0.0.1:7890" || scheme != "http" {
		t.Errorf("normalized = %q scheme = %q", normalized, scheme)
	}
	if _, _, ok := NormalizeProxyURLWithScheme("   ", "http"); ok {
		t.Error("blank input must not normalize")
	}
}

func TestProxyURLTrimsCombinesAndRejects(t *testing.T) {
	fields := NewFields(" http://proxy ", " 7890 ", " user ", " pass ")
	if fields.URL != "http://proxy" || fields.Port != "7890" {
		t.Errorf("fields were not trimmed: %+v", fields)
	}

	built, err := BuildProxyURL("http://proxy", "7890", "user", "pass")
	if err != nil {
		t.Fatal(err)
	}
	// Go's url.String keeps the form without reqwest's trailing slash; the
	// proxy target is identical.
	if built != "http://user:pass@proxy:7890" {
		t.Errorf("built = %q", built)
	}

	if _, err := BuildProxyURL("http://proxy", "not-a-port", "", ""); err == nil {
		t.Error("an invalid port must be rejected")
	}
	if built, err := BuildProxyURL("", "7890", "", ""); err != nil || built != "" {
		t.Errorf("empty url = %q err = %v, want empty without error", built, err)
	}
}

func TestSingleURLSettingsRouteByScheme(t *testing.T) {
	httpSettings, err := settingsFields(t, "http://proxy:7890")
	if err != nil {
		t.Fatal(err)
	}
	if httpSettings == nil {
		t.Fatal("expected proxy settings")
	}
	if httpSettings.AllProxy != "" {
		t.Errorf("all = %q, want unset", httpSettings.AllProxy)
	}
	if httpSettings.HTTPProxy != "http://proxy:7890" || httpSettings.HTTPSProxy != "http://proxy:7890" {
		t.Errorf("per-scheme slots = %+v", httpSettings)
	}
	if httpSettings.NoProxy != DefaultNoProxyValue {
		t.Error("the default no-proxy list was not applied")
	}

	socksSettings, err := settingsFields(t, "socks5://127.0.0.1:1080")
	if err != nil {
		t.Fatal(err)
	}
	if socksSettings.AllProxy != "socks5://127.0.0.1:1080" || socksSettings.HTTPProxy != "" {
		t.Errorf("socks slots = %+v", socksSettings)
	}

	if _, err := settingsFields(t, "ftp://proxy"); err == nil {
		t.Error("an unsupported scheme must be rejected")
	} else {
		var appErr *apperr.Error
		if !errors.As(err, &appErr) || appErr.Code() != apperr.CodeConfig {
			t.Errorf("scheme rejection = %v, want a config error", err)
		}
	}

	blank, err := settingsFields(t, "   ")
	if err != nil || blank != nil {
		t.Errorf("blank settings = %v err = %v, want nil without error", blank, err)
	}
}

// withEnv installs proxy environment variables for one test.
func withEnv(t *testing.T, values map[string]string) {
	t.Helper()
	previous := lookupEnv
	saved := map[string]string{}
	for key := range values {
		saved[key] = ""
	}
	lookupEnv = func(key string) (string, bool) {
		if value, ok := values[key]; ok {
			return value, true
		}
		return "", false
	}
	t.Cleanup(func() {
		lookupEnv = previous
		_ = saved
	})
}

func TestEnvironmentProxySettingsSplitsHTTPFamilyAllSlot(t *testing.T) {
	withEnv(t, map[string]string{"ALL_PROXY": "http://all-proxy:8080", "HTTP_PROXY": "http://slot-proxy:8080"})

	settings := EnvironmentProxySettings()
	if settings == nil {
		t.Fatal("expected environment proxy settings")
	}
	// The http-family all slot only fills unset per-scheme slots.
	if settings.HTTPProxy != "http://slot-proxy:8080" {
		t.Errorf("http slot = %q", settings.HTTPProxy)
	}
	if settings.HTTPSProxy != "http://all-proxy:8080" {
		t.Errorf("https slot = %q", settings.HTTPSProxy)
	}
	if settings.AllProxy != "" {
		t.Errorf("all slot = %q, want empty", settings.AllProxy)
	}
}

func TestEnvironmentProxySettingsMovesSocksIntoTheAllSlot(t *testing.T) {
	withEnv(t, map[string]string{"HTTP_PROXY": "socks5://127.0.0.1:1080", "HTTPS_PROXY": "http://https-proxy:8080"})

	settings := EnvironmentProxySettings()
	if settings == nil {
		t.Fatal("expected environment proxy settings")
	}
	if settings.AllProxy != "socks5://127.0.0.1:1080" {
		t.Errorf("all slot = %q", settings.AllProxy)
	}
	if settings.HTTPProxy != "" {
		t.Errorf("http slot = %q, want empty", settings.HTTPProxy)
	}
	if settings.HTTPSProxy != "http://https-proxy:8080" {
		t.Errorf("https slot = %q", settings.HTTPSProxy)
	}
}

func TestEnvironmentProxySettingsSkipsBlankAndMissing(t *testing.T) {
	withEnv(t, map[string]string{"HTTP_PROXY": "   "})

	if settings := EnvironmentProxySettings(); settings != nil {
		t.Errorf("blank-only environment produced %+v", settings)
	}
}

func TestParseConfiguredProxySettingsUsesTheStoredPassword(t *testing.T) {
	cfg := config.DefaultAppConfig()
	cfg.ProxyURL = "http://proxy"
	cfg.ProxyPort = "7890"
	cfg.ProxyUsername = "user"
	// The plaintext fallback stands in for the credential store here.
	cfg.ProxyPassword = "stored-secret"

	settings, err := ParseConfiguredProxySettings(&cfg)
	if err != nil {
		t.Fatal(err)
	}
	if settings == nil {
		t.Fatal("expected proxy settings")
	}
	if settings.HTTPProxy != "http://user:stored-secret@proxy:7890" {
		t.Errorf("built proxy = %q", settings.HTTPProxy)
	}
	if settings.Source != SourceAppConfig {
		t.Errorf("source = %v", settings.Source)
	}
}

func TestResolveProxyWithFallbacksPrefersConfiguredThenEnvironment(t *testing.T) {
	configured := NewSettings(SourceAppConfig, "", "http://configured:8080", "http://configured:8080", "")
	if resolved := ResolveProxyWithFallbacks(&configured); resolved.Source != SourceAppConfig {
		t.Errorf("configured proxy was not preferred: %+v", resolved)
	}

	withEnv(t, map[string]string{"HTTP_PROXY": "http://environment:8080"})
	if resolved := ResolveProxyWithFallbacks(nil); resolved == nil || resolved.Source != SourceEnvironment {
		t.Errorf("environment fallback = %+v", resolved)
	}
}
