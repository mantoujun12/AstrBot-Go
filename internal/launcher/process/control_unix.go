//go:build unix

package process

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
)

func supportsExecutablePathCheck() bool { return runtime.GOOS == "linux" }

func isProcessAlive(pid uint32) bool {
	err := syscall.Kill(int(pid), 0)
	return err == nil || err == syscall.EPERM
}

func getProcessExecutablePath(pid uint32) (string, bool) {
	if runtime.GOOS == "linux" {
		path, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
		if err != nil || path == "" {
			return "", false
		}
		return path, true
	}
	// Non-Linux Unix has no portable unprivileged exe path probe; callers
	// treat an unknown path according to the monitoring policy.
	return "", false
}

func resolveProcessExecutablePathNow(path string) (string, error) {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved, nil
	}
	return filepath.Abs(path)
}

func executablePathsMatch(expected, actual string) bool {
	if runtime.GOOS != "linux" {
		return true
	}
	return expected == actual
}

func forceKill(pid uint32) error {
	if err := syscall.Kill(-int(pid), syscall.SIGKILL); err == nil {
		return nil
	}
	if err := syscall.Kill(int(pid), syscall.SIGKILL); err != nil {
		return errProcess(fmt.Sprintf("Failed to kill process %d: %v", pid, err))
	}
	return nil
}

func gracefulSignal(pid uint32, expectedExecutablePath string) error {
	if runtime.GOOS == "linux" {
		actual, ok := getProcessExecutablePath(pid)
		if !ok || actual == "" {
			return errProcess(fmt.Sprintf("Refusing to send SIGINT: executable path for PID %d cannot be resolved", pid))
		}
		if !executablePathsMatch(normalizeExecutablePath(expectedExecutablePath), normalizeExecutablePath(actual)) {
			return errProcess(fmt.Sprintf("Refusing to send SIGINT: PID %d executable no longer matches", pid))
		}
	}
	if err := syscall.Kill(int(pid), syscall.SIGINT); err != nil {
		return errProcess(fmt.Sprintf("Failed to send SIGINT to PID %d: %v", pid, err))
	}
	return nil
}
