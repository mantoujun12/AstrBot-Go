//go:build windows

package autostart

import (
	"strings"

	"golang.org/x/sys/windows/registry"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
)

const runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`

func windowsEnabled() (bool, error) {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return false, apperr.Io(err.Error())
	}
	defer key.Close()
	value, _, err := key.GetStringValue(appName)
	if err == registry.ErrNotExist {
		return false, nil
	}
	if err != nil {
		return false, apperr.Io(err.Error())
	}
	return strings.TrimSpace(value) != "", nil
}

func windowsSet(exe string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return apperr.Io(err.Error())
	}
	defer key.Close()
	if err := key.SetStringValue(appName, `"`+exe+`" `+autostartArg); err != nil {
		return apperr.Io(err.Error())
	}
	return nil
}

func windowsRemove() error {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err == registry.ErrNotExist {
		return nil
	}
	if err != nil {
		return apperr.Io(err.Error())
	}
	defer key.Close()
	if err := key.DeleteValue(appName); err != nil && err != registry.ErrNotExist {
		return apperr.Io(err.Error())
	}
	return nil
}
