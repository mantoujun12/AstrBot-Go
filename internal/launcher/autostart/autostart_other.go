//go:build !windows

package autostart

func windowsEnabled() (bool, error) { return false, nil }
func windowsSet(string) error       { return nil }
func windowsRemove() error          { return nil }
