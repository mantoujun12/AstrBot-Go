// Package notify dispatches OS notifications gated by launcher settings.
package notify

import (
	"encoding/base64"
	"log/slog"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"unicode/utf16"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/i18n"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/platform"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

type Category int

const (
	Alert Category = iota
	Completion
)

const (
	notificationFocusProtocol = "astrbot-go"
	notificationFocusURL      = notificationFocusProtocol + "://focus"
)

type Gate struct{ master, alerts, completions bool }

func gateFromConfig(cfg *config.AppConfig) Gate {
	return Gate{master: cfg.NotificationsEnabled, alerts: cfg.NotificationAlertsEnabled, completions: cfg.NotificationCompletionsEnabled}
}

func (g Gate) Allows(category Category, windowActive bool) bool {
	if !g.master {
		return false
	}
	if category == Alert {
		return g.alerts
	}
	return g.completions && !windowActive
}

func currentGate() Gate {
	if cfg, err := config.LoadConfig(); err == nil {
		return gateFromConfig(&cfg)
	}
	cfg := config.DefaultAppConfig()
	return gateFromConfig(&cfg)
}

func mainWindowActive() bool {
	app := application.Get()
	if app == nil {
		return false
	}
	window, ok := app.Window.GetByName("main")
	if !ok || window == nil {
		return false
	}
	return window.IsVisible() && window.IsFocused()
}

func focusMainWindow() {
	app := application.Get()
	if app == nil {
		return
	}
	if window, ok := app.Window.GetByName("main"); ok && window != nil {
		window.Show()
		window.UnMinimise()
		window.Focus()
	}
}

var clickToFocus atomic.Pointer[func()]

// SetClickToFocus installs the callback invoked when the user clicks a
// notification. Passing nil restores the default main-window focus behavior.
func SetClickToFocus(handler func()) {
	if handler == nil {
		clickToFocus.Store(nil)
		return
	}
	clickToFocus.Store(&handler)
}

// HandleClick runs the installed click-to-focus callback, falling back to
// focusing the main window when none is installed. Platform integrations call
// it when a notification activation is reported.
func HandleClick() {
	if handler := clickToFocus.Load(); handler != nil {
		(*handler)()
		return
	}
	focusMainWindow()
}

// Send shows one OS notification when the gate allows it.
func Send(category Category, title, body string) {
	if !currentGate().Allows(category, mainWindowActive()) {
		return
	}
	go func() {
		if err := dispatch(title, body); err != nil {
			slog.Warn("Failed to show OS notification: " + redact.Text(err.Error()))
		}
	}()
}

func isDefaultNotificationAction(action string) bool {
	switch action {
	case "", "DEFAULT_ACTION", "com.apple.UNNotificationDefaultActionIdentifier":
		return true
	default:
		return false
	}
}

func dispatch(title, body string) error {
	switch runtime.GOOS {
	case "windows":
		return dispatchWindows(title, body)
	case "darwin":
		return dispatchDarwin(title, body)
	case "linux":
		return dispatchLinux(title, body)
	default:
		return nil
	}
}

func dispatchLinux(title, body string) error {
	if err := dispatchNative(title, body); err == nil {
		return nil
	} else {
		slog.Debug("Desktop notification service unavailable, falling back to notify-send: " + redact.Text(err.Error()))
	}
	// notify-send cannot report activation clicks; clicks only work through the
	// D-Bus notification service above.
	cmd := exec.Command("notify-send", "--app-name=AstrBot Go", "--icon=astrbot-go", title, body)
	platform.HideWindow(cmd)
	if err := cmd.Run(); err != nil {
		slog.Debug("notify-send unavailable: " + redact.Text(err.Error()))
	}
	return nil
}

func dispatchDarwin(title, body string) error {
	if err := dispatchNative(title, body); err == nil {
		return nil
	} else {
		slog.Debug("Native notifications unavailable, falling back to osascript: " + redact.Text(err.Error()))
	}
	script := "display notification " + quoteApple(body) + " with title " + quoteApple(title)
	cmd := exec.Command("osascript", "-e", script)
	platform.HideWindow(cmd)
	return cmd.Start()
}

func quoteApple(value string) string {
	value = strings.ReplaceAll(value, "\\", "\\\\")
	value = strings.ReplaceAll(value, "\"", "\\\"")
	return "\"" + value + "\""
}

func psEscape(value string) string {
	return strings.ReplaceAll(value, "'", "''")
}

// SendWindowsToastScript builds the base64 UTF-16LE encoded PowerShell command.
func SendWindowsToastScript(title, body string) string {
	script := `[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType=WindowsRuntime] > $null; [Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom.XmlDocument, ContentType=WindowsRuntime] > $null; $xml = [Windows.Data.Xml.Dom.XmlDocument]::new(); $xml.LoadXml('<toast activationType="protocol" launch="` + notificationFocusURL + `"><visual><binding template="ToastText02"><text id="1">' + [System.Security.SecurityElement]::Escape('` + psEscape(title) + `') + '</text><text id="2">' + [System.Security.SecurityElement]::Escape('` + psEscape(body) + `') + '</text></binding></visual></toast>'); [Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('com.github.mantoujun12.astrbot-go').Show([Windows.UI.Notifications.ToastNotification]::new($xml));`
	units := utf16.Encode([]rune(script))
	raw := make([]byte, len(units)*2)
	for i, u := range units {
		raw[i*2] = byte(u)
		raw[i*2+1] = byte(u >> 8)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

func dispatchWindows(title, body string) error {
	registerFocusProtocol()
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-EncodedCommand", SendWindowsToastScript(title, body))
	platform.HideWindow(cmd)
	return cmd.Start()
}

func formatBytes(value float64) string {
	const gib, mib, kib = 1024 * 1024 * 1024, 1024 * 1024, 1024
	switch {
	case value >= gib:
		return formatFloat(value/gib, 1) + " GB"
	case value >= mib:
		return formatFloat(value/mib, 0) + " MB"
	case value >= kib:
		return formatFloat(value/kib, 0) + " KB"
	default:
		return formatFloat(value, 0) + " B"
	}
}

func formatFloat(value float64, decimals int) string {
	return strconv.FormatFloat(value, 'f', decimals, 64)
}

// NotifyResourceAlert reports a resource threshold breach (alerts ignore focus).
func NotifyResourceAlert(instanceID, metric string, value, threshold float64) {
	locale := i18n.Current()
	name := instanceID
	if manifest, err := config.LoadManifest(); err == nil {
		if inst, ok := manifest.Instances[instanceID]; ok && inst.Name != "" {
			name = inst.Name
		}
	}
	var valueText, thresholdText string
	if metric == "cpu" {
		valueText = formatFloat(value, 1) + "%"
		thresholdText = formatFloat(threshold, 1) + "%"
	} else {
		valueText = formatBytes(value)
		thresholdText = formatBytes(threshold)
	}
	Send(Alert,
		locale.NotifyResourceAlertTitle(),
		locale.NotifyResourceAlertBody(name, locale.NotifyResourceMetric(metric), valueText, thresholdText))
}

// NotifyInstanceExit reports an unexpected exit, honoring the caller's notify switch.
func NotifyInstanceExit(name, reason string, attempt, maxRetries uint32, willRetry bool) {
	locale := i18n.Current()
	restart := locale.NotifyInstanceExitRetriesExhausted()
	if willRetry {
		restart = locale.NotifyInstanceExitRestarting(attempt, maxRetries)
	}
	detail := reason + " · " + restart
	if strings.HasPrefix(reason, "launch failed:") {
		detail = restart
	}
	Send(Alert, locale.NotifyInstanceExitTitle(), locale.NotifyInstanceExitBody(name, detail))
}

// NotifyTaskFinished reports terminal task success/failure.
func NotifyTaskFinished(kind string, succeeded bool, detail string) {
	Send(Completion, i18n.Current().NotifyTaskFinishedTitle(kind, succeeded), detail)
}

// NotifyScheduledJob reports a scheduler action outcome.
func NotifyScheduledJob(name, action string, succeeded bool) {
	locale := i18n.Current()
	Send(Completion,
		locale.NotifyScheduledJobTitle(succeeded),
		locale.NotifyScheduledJobBody(name, locale.NotifyScheduledAction(action)))
}

// NotifyUpdateAvailable reports a newer launcher version.
func NotifyUpdateAvailable(version string) {
	locale := i18n.Current()
	Send(Completion, locale.NotifyUpdateAvailableTitle(), locale.NotifyUpdateAvailableBody(version))
}
