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

func TestNotificationMethodsReturnNonEmptyStringsForAllLocales(t *testing.T) {
	for _, l := range []i18n.Locale{i18n.ZhCn, i18n.EnUs, i18n.RuRu, i18n.JaJp} {
		checks := []struct {
			name string
			got  string
		}{
			{"NotifyResourceAlertTitle", l.NotifyResourceAlertTitle()},
			{"NotifyResourceMetric/cpu", l.NotifyResourceMetric("cpu")},
			{"NotifyResourceMetric/memory", l.NotifyResourceMetric("memory")},
			{"NotifyResourceMetric/disk", l.NotifyResourceMetric("disk")},
			{"NotifyResourceAlertBody", l.NotifyResourceAlertBody("inst", l.NotifyResourceMetric("memory"), "80.0%", "90.0%")},
			{"NotifyInstanceExitTitle", l.NotifyInstanceExitTitle()},
			{"NotifyInstanceExitRestarting", l.NotifyInstanceExitRestarting(2, 5)},
			{"NotifyInstanceExitRetriesExhausted", l.NotifyInstanceExitRetriesExhausted()},
			{"NotifyTaskFinishedTitle/ok", l.NotifyTaskFinishedTitle("download", true)},
			{"NotifyTaskFinishedTitle/fail", l.NotifyTaskFinishedTitle("download", false)},
			{"NotifyScheduledJobTitle/ok", l.NotifyScheduledJobTitle(true)},
			{"NotifyScheduledJobTitle/fail", l.NotifyScheduledJobTitle(false)},
			{"NotifyScheduledAction/start", l.NotifyScheduledAction("start_instance")},
			{"NotifyScheduledAction/backup", l.NotifyScheduledAction("backup")},
			{"NotifyScheduledJobBody", l.NotifyScheduledJobBody("nightly", l.NotifyScheduledAction("backup"))},
			{"NotifyUpdateAvailableTitle", l.NotifyUpdateAvailableTitle()},
			{"NotifyUpdateAvailableBody", l.NotifyUpdateAvailableBody("1.2.3")},
		}
		for _, check := range checks {
			if check.got == "" {
				t.Errorf("%s %s returned empty string", l, check.name)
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
