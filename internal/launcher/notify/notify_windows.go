//go:build windows

package notify

import (
	"errors"
	"log/slog"
	"os"
	"strings"
	"sync"

	"golang.org/x/sys/windows/registry"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

var focusProtocolOnce sync.Once

// registerFocusProtocol registers a per-user URL handler so clicking a toast
// re-launches the app through the single-instance focus path.
func registerFocusProtocol() {
	focusProtocolOnce.Do(func() {
		exe, err := os.Executable()
		if err != nil {
			slog.Debug("Notification focus protocol unavailable: " + redact.Text(err.Error()))
			return
		}
		if err := registerFocusProtocolFor(exe); err != nil {
			slog.Debug("Failed to register notification focus protocol: " + redact.Text(err.Error()))
		}
	})
}

func registerFocusProtocolFor(exe string) error {
	if strings.Contains(exe, `"`) {
		return errors.New("executable path is not valid in a protocol command")
	}
	basePath := `Software\Classes\` + notificationFocusProtocol
	key, _, err := registry.CreateKey(registry.CURRENT_USER, basePath, registry.WRITE)
	if err != nil {
		return err
	}
	if err := key.SetStringValue("", "URL:AstrBot Go notification focus"); err != nil {
		_ = key.Close()
		return err
	}
	if err := key.SetStringValue("URL Protocol", ""); err != nil {
		_ = key.Close()
		return err
	}
	if err := key.Close(); err != nil {
		return err
	}
	commandKey, _, err := registry.CreateKey(registry.CURRENT_USER, basePath+`\shell\open\command`, registry.WRITE)
	if err != nil {
		return err
	}
	defer func() { _ = commandKey.Close() }()
	return commandKey.SetStringValue("", focusProtocolCommand(exe))
}

func focusProtocolCommand(exe string) string {
	return `"` + exe + `" "%1"`
}
