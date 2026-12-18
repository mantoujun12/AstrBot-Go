package i18n

import (
	"testing"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
)

func TestResolveMapsExplicitPreferences(t *testing.T) {
	cases := map[config.LanguagePreference]Locale{
		config.LanguageZhCN: ZhCn,
		config.LanguageEnUS: EnUs,
		config.LanguageRuRU: RuRu,
		config.LanguageJaJP: JaJp,
	}
	for preference, want := range cases {
		if got := Resolve(preference); got != want {
			t.Errorf("Resolve(%s) = %s, want %s", preference, got, want)
		}
	}
}

func TestSystemPreferenceUsesTheDetectedLocale(t *testing.T) {
	previous := detectFn
	detectFn = func() Locale { return RuRu }
	t.Cleanup(func() { detectFn = previous })

	if got := Resolve(config.LanguageSystem); got != RuRu {
		t.Errorf("Resolve(system) = %s, want the detected locale", got)
	}
}

func TestLocaleFromTagPrefersLanguagePrefix(t *testing.T) {
	cases := map[string]Locale{
		"zh-CN":       ZhCn,
		"zh_TW":       ZhCn,
		"en_US.UTF-8": EnUs,
		"ru-RU":       RuRu,
		"ja_JP":       JaJp,
		"de-DE":       defaultLocale,
		"":            defaultLocale,
	}
	for tag, want := range cases {
		if got := localeFromTag(tag); got != want {
			t.Errorf("localeFromTag(%q) = %s, want %s", tag, got, want)
		}
	}
}

func TestMessagesKeepPunctuationPerLocale(t *testing.T) {
	if got := ZhCn.ProxyTestFailed(); got != "代理配置错误，无法连接 cloudflare.com 或 baidu.com" {
		t.Errorf("zh message = %q", got)
	}
	if got := EnUs.HTTPClientBuildFailed("boom"); got != "Failed to create the HTTP client: boom" {
		t.Errorf("en message = %q", got)
	}
	if got := ZhCn.HTTPClientBuildFailed("boom"); got != "创建网络客户端失败：boom" {
		t.Errorf("zh full-width colon lost: %q", got)
	}
}

func TestTrayMethodsReturnNonEmptyStringsForAllLocales(t *testing.T) {
	for _, locale := range []Locale{ZhCn, EnUs, RuRu, JaJp} {
		checks := []struct {
			name string
			got  string
		}{
			{"TrayShow", locale.TrayShow()},
			{"TraySettings", locale.TraySettings()},
			{"TrayChat", locale.TrayChat()},
			{"TrayQuit", locale.TrayQuit()},
			{"TrayNoInstances", locale.TrayNoInstances()},
			{"TrayInstances", locale.TrayInstances(2)},
			{"TrayStatus", locale.TrayStatus(1, 2)},
			{"InstanceState/running", locale.InstanceState("running")},
			{"InstanceState/stopped", locale.InstanceState("stopped")},
			{"TrayStart", locale.TrayStart()},
			{"TrayRestart", locale.TrayRestart()},
			{"TrayOpenWebUI", locale.TrayOpenWebUI()},
			{"TrayDurationLessMinute", locale.TrayDurationLessMinute()},
			{"TrayDurationMinutes", locale.TrayDurationMinutes(5)},
			{"TrayDurationHours", locale.TrayDurationHours(2)},
			{"TrayDurationHoursMinutes", locale.TrayDurationHoursMinutes(2, 5)},
		}
		for _, check := range checks {
			if check.got == "" {
				t.Errorf("%s %s returned empty string", locale, check.name)
			}
		}
	}
}
