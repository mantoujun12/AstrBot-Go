package notify

import (
	"encoding/base64"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/i18n"
)

func TestGateStillControlsAlertAndCompletionVisibility(t *testing.T) {
	gate := Gate{master: true, alerts: true, completions: true}
	if !gate.Allows(Alert, true) {
		t.Fatal("resource alerts must ignore focus")
	}
	if gate.Allows(Completion, true) || !gate.Allows(Completion, false) {
		t.Fatal("completion notifications require an inactive window")
	}
	if (Gate{master: true, alerts: false, completions: true}).Allows(Alert, false) {
		t.Fatal("disabled resource alerts must be suppressed")
	}
	if (Gate{master: false, alerts: true, completions: true}).Allows(Completion, false) {
		t.Fatal("master switch must suppress completions")
	}
}

func TestNotificationCatalogCoversEveryLocale(t *testing.T) {
	cases := []struct {
		locale           i18n.Locale
		resourceTitle    string
		memoryMetric     string
		diskMetric       string
		otherMetric      string
		resourceBody     string
		exitTitle        string
		exitBody         string
		restarting       string
		exhausted        string
		downloadOK       string
		downloadFailed   string
		deployOK         string
		deployFailed     string
		backupOK         string
		backupFailed     string
		repairOK         string
		repairFailed     string
		scheduledOK      string
		scheduledFailed  string
		actionStart      string
		actionStop       string
		actionBackup     string
		actionHotBackup  string
		actionClearCache string
		scheduledBody    string
		updateTitle      string
		updateBody       string
	}{
		{
			locale:        i18n.ZhCn,
			resourceTitle: "资源使用告警", memoryMetric: "内存", diskMetric: "磁盘", otherMetric: "资源",
			resourceBody: "inst：内存 当前 80.0%，阈值 90.0%",
			exitTitle:    "实例已意外退出", exitBody: "inst：crash · 自动重启次数已用完",
			restarting: "自动重启中（第 2/5 次）", exhausted: "自动重启次数已用完",
			downloadOK: "下载完成", downloadFailed: "下载失败",
			deployOK: "部署完成", deployFailed: "部署失败",
			backupOK: "备份完成", backupFailed: "备份失败",
			repairOK: "修复完成", repairFailed: "修复失败",
			scheduledOK: "定时任务完成", scheduledFailed: "定时任务失败",
			actionStart: "启动实例", actionStop: "停止实例", actionBackup: "备份",
			actionHotBackup: "备份并重启", actionClearCache: "清理缓存",
			scheduledBody: "nightly（备份）",
			updateTitle:   "发现新版本", updateBody: "AstrBot Go 1.2.3 已可用",
		},
		{
			locale:        i18n.EnUs,
			resourceTitle: "Resource Alert", memoryMetric: "Memory", diskMetric: "Disk", otherMetric: "Resource",
			resourceBody: "inst: Memory at 80.0% (threshold 90.0%)",
			exitTitle:    "Instance Exited Unexpectedly", exitBody: "inst: crash · auto-restart retries exhausted",
			restarting: "auto-restarting (attempt 2 of 5)", exhausted: "auto-restart retries exhausted",
			downloadOK: "Download Completed", downloadFailed: "Download Failed",
			deployOK: "Deployment Completed", deployFailed: "Deployment Failed",
			backupOK: "Backup Completed", backupFailed: "Backup Failed",
			repairOK: "Repair Completed", repairFailed: "Repair Failed",
			scheduledOK: "Scheduled Task Completed", scheduledFailed: "Scheduled Task Failed",
			actionStart: "Start instance", actionStop: "Stop instance", actionBackup: "Backup",
			actionHotBackup: "Back up and restart", actionClearCache: "Clear cache",
			scheduledBody: "nightly (Backup)",
			updateTitle:   "Update Available", updateBody: "AstrBot Go 1.2.3 is available",
		},
		{
			locale:        i18n.RuRu,
			resourceTitle: "Предупреждение о ресурсах", memoryMetric: "Память", diskMetric: "Диск", otherMetric: "Ресурс",
			resourceBody: "inst: Память — 80.0% (порог: 90.0%)",
			exitTitle:    "Экземпляр неожиданно завершился", exitBody: "inst: crash · попытки автоматического перезапуска исчерпаны",
			restarting: "автоматический перезапуск (попытка 2 из 5)", exhausted: "попытки автоматического перезапуска исчерпаны",
			downloadOK: "Загрузка завершена", downloadFailed: "Ошибка загрузки",
			deployOK: "Развёртывание завершено", deployFailed: "Ошибка развёртывания",
			backupOK: "Резервное копирование завершено", backupFailed: "Ошибка резервного копирования",
			repairOK: "Восстановление завершено", repairFailed: "Ошибка восстановления",
			scheduledOK: "Запланированная задача выполнена", scheduledFailed: "Запланированная задача не выполнена",
			actionStart: "Запуск экземпляра", actionStop: "Остановка экземпляра", actionBackup: "Резервное копирование",
			actionHotBackup: "Резервное копирование с перезапуском", actionClearCache: "Очистка кэша",
			scheduledBody: "nightly (Резервное копирование)",
			updateTitle:   "Доступно обновление", updateBody: "Доступна версия AstrBot Go 1.2.3",
		},
		{
			locale:        i18n.JaJp,
			resourceTitle: "リソース使用の警告", memoryMetric: "メモリ", diskMetric: "ディスク", otherMetric: "リソース",
			resourceBody: "inst：メモリ が 80.0%（しきい値 90.0%）",
			exitTitle:    "インスタンスが予期せず終了しました", exitBody: "inst：crash · 自動再起動の上限に達しました",
			restarting: "自動再起動中（2/5 回目）", exhausted: "自動再起動の上限に達しました",
			downloadOK: "ダウンロード完了", downloadFailed: "ダウンロード失敗",
			deployOK: "デプロイ完了", deployFailed: "デプロイ失敗",
			backupOK: "バックアップ完了", backupFailed: "バックアップ失敗",
			repairOK: "修復完了", repairFailed: "修復失敗",
			scheduledOK: "スケジュールタスク完了", scheduledFailed: "スケジュールタスク失敗",
			actionStart: "インスタンスを起動", actionStop: "インスタンスを停止", actionBackup: "バックアップ",
			actionHotBackup: "バックアップして再起動", actionClearCache: "キャッシュをクリア",
			scheduledBody: "nightly（バックアップ）",
			updateTitle:   "新しいバージョンが利用可能です", updateBody: "AstrBot Go 1.2.3 が利用可能です",
		},
	}
	for _, tc := range cases {
		l := tc.locale
		checks := []struct {
			name string
			got  string
			want string
		}{
			{"resource title", l.NotifyResourceAlertTitle(), tc.resourceTitle},
			{"metric cpu", l.NotifyResourceMetric("cpu"), "CPU"},
			{"metric memory", l.NotifyResourceMetric("memory"), tc.memoryMetric},
			{"metric disk", l.NotifyResourceMetric("disk"), tc.diskMetric},
			{"metric other", l.NotifyResourceMetric("gpu"), tc.otherMetric},
			{"resource body", l.NotifyResourceAlertBody("inst", l.NotifyResourceMetric("memory"), "80.0%", "90.0%"), tc.resourceBody},
			{"exit title", l.NotifyInstanceExitTitle(), tc.exitTitle},
			{"exit body", l.NotifyInstanceExitBody("inst", "crash · "+tc.exhausted), tc.exitBody},
			{"restarting", l.NotifyInstanceExitRestarting(2, 5), tc.restarting},
			{"exhausted", l.NotifyInstanceExitRetriesExhausted(), tc.exhausted},
			{"download ok", l.NotifyTaskFinishedTitle("download", true), tc.downloadOK},
			{"download failed", l.NotifyTaskFinishedTitle("download", false), tc.downloadFailed},
			{"deploy ok", l.NotifyTaskFinishedTitle("deploy", true), tc.deployOK},
			{"deploy failed", l.NotifyTaskFinishedTitle("deploy", false), tc.deployFailed},
			{"backup ok", l.NotifyTaskFinishedTitle("backup", true), tc.backupOK},
			{"backup failed", l.NotifyTaskFinishedTitle("backup", false), tc.backupFailed},
			{"repair ok", l.NotifyTaskFinishedTitle("repair", true), tc.repairOK},
			{"repair failed", l.NotifyTaskFinishedTitle("repair", false), tc.repairFailed},
			{"scheduled ok", l.NotifyScheduledJobTitle(true), tc.scheduledOK},
			{"scheduled failed", l.NotifyScheduledJobTitle(false), tc.scheduledFailed},
			{"action start", l.NotifyScheduledAction("start_instance"), tc.actionStart},
			{"action stop", l.NotifyScheduledAction("stop_instance"), tc.actionStop},
			{"action backup", l.NotifyScheduledAction("backup"), tc.actionBackup},
			{"action hot backup", l.NotifyScheduledAction("hot_backup"), tc.actionHotBackup},
			{"action clear cache", l.NotifyScheduledAction("clear_cache"), tc.actionClearCache},
			{"scheduled body", l.NotifyScheduledJobBody("nightly", l.NotifyScheduledAction("backup")), tc.scheduledBody},
			{"update title", l.NotifyUpdateAvailableTitle(), tc.updateTitle},
			{"update body", l.NotifyUpdateAvailableBody("1.2.3"), tc.updateBody},
		}
		for _, check := range checks {
			if check.got != check.want {
				t.Errorf("%s %s = %q, want %q", l, check.name, check.got, check.want)
			}
		}
	}
}

func TestClickToFocusHookRunsInstalledCallback(t *testing.T) {
	defer SetClickToFocus(nil)
	calls := 0
	SetClickToFocus(func() { calls++ })
	HandleClick()
	HandleClick()
	if calls != 2 {
		t.Fatalf("click hook calls = %d, want 2", calls)
	}
}

func TestDefaultNotificationActionAcceptsClickIdentifiers(t *testing.T) {
	for _, action := range []string{"", "DEFAULT_ACTION", "com.apple.UNNotificationDefaultActionIdentifier"} {
		if !isDefaultNotificationAction(action) {
			t.Errorf("isDefaultNotificationAction(%q) = false", action)
		}
	}
	for _, action := range []string{"dismiss", "custom-action"} {
		if isDefaultNotificationAction(action) {
			t.Errorf("isDefaultNotificationAction(%q) = true", action)
		}
	}
}

func TestWindowsToastActivatesFocusProtocolAndEscapesText(t *testing.T) {
	encoded := SendWindowsToastScript("O'Brien & <Title>", "body 'quoted'")
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	units := make([]uint16, len(raw)/2)
	for i := range units {
		units[i] = uint16(raw[i*2]) | uint16(raw[i*2+1])<<8
	}
	script := string(utf16.Decode(units))
	for _, needle := range []string{
		`<toast activationType="protocol" launch="astrbot-go://focus">`,
		`Escape('O''Brien & <Title>')`,
		`Escape('body ''quoted''')`,
	} {
		if !strings.Contains(script, needle) {
			t.Errorf("toast script missing %q:\n%s", needle, script)
		}
	}
}
