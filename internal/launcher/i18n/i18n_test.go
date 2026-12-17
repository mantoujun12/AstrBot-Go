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

func TestTrayLabelsCoverEveryLocale(t *testing.T) {
	cases := []struct {
		locale       Locale
		show         string
		settings     string
		chat         string
		quit         string
		noInstances  string
		instances    string
		status       string
		running      string
		starting     string
		stopping     string
		stopped      string
		start        string
		restart      string
		openWebui    string
		lessMinute   string
		minutes      string
		hours        string
		hoursMinutes string
	}{
		{
			locale: ZhCn, show: "显示窗口", settings: "打开设置", chat: "打开聊天", quit: "退出",
			noInstances: "暂无实例", instances: "实例（2）", status: "1 个运行中 · 共 2 个实例",
			running: "运行中", starting: "启动中", stopping: "停止中", stopped: "已停止",
			start: "启动", restart: "重启", openWebui: "打开 WebUI",
			lessMinute: "< 1 分", minutes: "5 分", hours: "2 小时", hoursMinutes: "2 小时 5 分",
		},
		{
			locale: EnUs, show: "Show Window", settings: "Open Settings", chat: "Open Chat", quit: "Quit",
			noInstances: "No instances", instances: "Instances (2)", status: "1 running · 2 total",
			running: "Running", starting: "Starting", stopping: "Stopping", stopped: "Stopped",
			start: "Start", restart: "Restart", openWebui: "Open WebUI",
			lessMinute: "< 1 min", minutes: "5 min", hours: "2 h", hoursMinutes: "2 h 5 min",
		},
		{
			locale: RuRu, show: "Показать окно", settings: "Открыть настройки", chat: "Открыть чат", quit: "Выход",
			noInstances: "Нет экземпляров", instances: "Экземпляры (2)", status: "Работает: 1 · всего: 2",
			running: "Работает", starting: "Запуск", stopping: "Остановка", stopped: "Остановлен",
			start: "Запустить", restart: "Перезапустить", openWebui: "Открыть WebUI",
			lessMinute: "< 1 мин", minutes: "5 мин", hours: "2 ч", hoursMinutes: "2 ч 5 мин",
		},
		{
			locale: JaJp, show: "ウィンドウを表示", settings: "設定を開く", chat: "チャットを開く", quit: "終了",
			noInstances: "インスタンスなし", instances: "インスタンス（2）", status: "1 個実行中 · 全 2 個",
			running: "実行中", starting: "起動中", stopping: "停止中", stopped: "停止済み",
			start: "起動", restart: "再起動", openWebui: "WebUI を開く",
			lessMinute: "1 分未満", minutes: "5 分", hours: "2 時間", hoursMinutes: "2 時間 5 分",
		},
	}
	for _, tc := range cases {
		checks := []struct {
			name string
			got  string
			want string
		}{
			{"TrayShow", tc.locale.TrayShow(), tc.show},
			{"TraySettings", tc.locale.TraySettings(), tc.settings},
			{"TrayChat", tc.locale.TrayChat(), tc.chat},
			{"TrayQuit", tc.locale.TrayQuit(), tc.quit},
			{"TrayNoInstances", tc.locale.TrayNoInstances(), tc.noInstances},
			{"TrayInstances", tc.locale.TrayInstances(2), tc.instances},
			{"TrayStatus", tc.locale.TrayStatus(1, 2), tc.status},
			{"InstanceState running", tc.locale.InstanceState("running"), tc.running},
			{"InstanceState starting", tc.locale.InstanceState("starting"), tc.starting},
			{"InstanceState stopping", tc.locale.InstanceState("stopping"), tc.stopping},
			{"InstanceState stopped", tc.locale.InstanceState("stopped"), tc.stopped},
			{"TrayStart", tc.locale.TrayStart(), tc.start},
			{"TrayRestart", tc.locale.TrayRestart(), tc.restart},
			{"TrayOpenWebUI", tc.locale.TrayOpenWebUI(), tc.openWebui},
			{"TrayDurationLessMinute", tc.locale.TrayDurationLessMinute(), tc.lessMinute},
			{"TrayDurationMinutes", tc.locale.TrayDurationMinutes(5), tc.minutes},
			{"TrayDurationHours", tc.locale.TrayDurationHours(2), tc.hours},
			{"TrayDurationHoursMinutes", tc.locale.TrayDurationHoursMinutes(2, 5), tc.hoursMinutes},
		}
		for _, check := range checks {
			if check.got != check.want {
				t.Errorf("%s %s = %q, want %q", tc.locale, check.name, check.got, check.want)
			}
		}
	}
}
