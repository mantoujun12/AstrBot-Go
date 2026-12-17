// Package autostart manages launching the launcher at user login.
package autostart

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
)

const (
	appName      = "AstrBot Go"
	autostartArg = "--autostart"
	linuxDesktop = "astrbot-go.desktop"
	darwinPlist  = "com.github.mantoujun12.astrbot-go.plist"
	launchdLabel = "com.github.mantoujun12.astrbot-go"
)

func executablePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", apperr.Io(err.Error())
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return exe, nil
}

func Enabled() (bool, error) {
	switch runtime.GOOS {
	case "windows":
		return windowsEnabled()
	case "darwin":
		return darwinEnabled()
	default:
		return linuxEnabled()
	}
}

func Enable() error {
	exe, err := executablePath()
	if err != nil {
		return err
	}
	switch runtime.GOOS {
	case "windows":
		return windowsSet(exe)
	case "darwin":
		return darwinSet(exe)
	default:
		return linuxSet(exe)
	}
}

func Disable() error {
	switch runtime.GOOS {
	case "windows":
		return windowsRemove()
	case "darwin":
		return darwinRemove()
	default:
		return linuxRemove()
	}
}

func linuxDesktopPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "autostart", linuxDesktop)
}

func linuxEnabled() (bool, error) {
	_, err := os.Stat(linuxDesktopPath())
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, apperr.Io(err.Error())
}

func linuxSet(exe string) error {
	path := linuxDesktopPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return apperr.Io(err.Error())
	}
	quoted := strings.NewReplacer("\\", "\\\\", "\"", "\\\"").Replace(exe)
	content := "[Desktop Entry]\nType=Application\nName=" + appName + "\nExec=\"" + quoted + "\" " + autostartArg + "\nX-GNOME-Autostart-enabled=true\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return apperr.Io(err.Error())
	}
	return nil
}

func linuxRemove() error {
	if err := os.Remove(linuxDesktopPath()); err != nil && !os.IsNotExist(err) {
		return apperr.Io(err.Error())
	}
	return nil
}

func darwinPlistPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "astrbot-go.plist")
	}
	return filepath.Join(home, "Library", "LaunchAgents", darwinPlist)
}

func darwinEnabled() (bool, error) {
	_, err := os.Stat(darwinPlistPath())
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, apperr.Io(err.Error())
}

func darwinSet(exe string) error {
	path := darwinPlistPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return apperr.Io(err.Error())
	}
	escaped := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(exe)
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>` + launchdLabel + `</string>
<key>ProgramArguments</key><array><string>` + escaped + `</string><string>` + autostartArg + `</string></array>
<key>RunAtLoad</key><true/>
</dict></plist>
`
	if err := os.WriteFile(path, []byte(plist), 0o644); err != nil {
		return apperr.Io(err.Error())
	}
	return nil
}

func darwinRemove() error {
	if err := os.Remove(darwinPlistPath()); err != nil && !os.IsNotExist(err) {
		return apperr.Io(err.Error())
	}
	return nil
}
