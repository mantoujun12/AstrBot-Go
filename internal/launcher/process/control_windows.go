//go:build windows

package process

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"golang.org/x/sys/windows"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/platform"
)

var (
	kernel32              = syscall.NewLazyDLL("kernel32.dll")
	procFreeConsole       = kernel32.NewProc("FreeConsole")
	procAttachConsole     = kernel32.NewProc("AttachConsole")
	consoleSignalMu       sync.Mutex
	consoleSignalInFlight = map[uint32]bool{}
)

func supportsExecutablePathCheck() bool { return true }

func isProcessAlive(pid uint32) bool {
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return false
	}
	defer func() { _ = windows.CloseHandle(handle) }()
	event, err := windows.WaitForSingleObject(handle, 0)
	if err != nil {
		return false
	}
	return event == uint32(windows.WAIT_TIMEOUT)
}

func getProcessExecutablePath(pid uint32) (string, bool) {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", false
	}
	defer func() { _ = windows.CloseHandle(handle) }()
	buffer := make([]uint16, 32768)
	size := uint32(len(buffer))
	if err := windows.QueryFullProcessImageName(handle, 0, &buffer[0], &size); err != nil {
		return "", false
	}
	return syscall.UTF16ToString(buffer[:size]), true
}

func resolveProcessExecutablePathNow(path string) (string, error) {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved, nil
	}
	return filepath.Abs(path)
}

func normalizeWindowsPath(path string) string {
	value := strings.ReplaceAll(path, "/", `\`)
	value = strings.TrimPrefix(value, `\\?\`)
	return strings.ToLower(value)
}

func isPythonComponentExecutable(path string) bool {
	actual := normalizeWindowsPath(path)
	for _, runtime := range []string{"py310", "py312"} {
		dir, err := paths.PythonRuntimeDir(runtime)
		if err != nil {
			continue
		}
		if actual == normalizeWindowsPath(paths.PythonExePath(dir)) {
			return true
		}
	}
	return false
}

func executablePathsMatch(expected, actual string) bool {
	expectedNorm := normalizeWindowsPath(expected)
	actualNorm := normalizeWindowsPath(actual)
	if expectedNorm == actualNorm {
		return true
	}
	return isPythonComponentExecutable(actual)
}

func forceKill(pid uint32) error {
	cmd := exec.Command("taskkill", "/PID", strconv.FormatUint(uint64(pid), 10), "/T", "/F")
	platform.HideWindow(cmd)
	output, err := cmd.Output()
	if err == nil {
		return nil
	}
	if exitErr, ok := err.(*exec.ExitError); ok {
		stderr := strings.TrimSpace(string(exitErr.Stderr))
		stdout := strings.TrimSpace(string(output))
		detail := stderr
		if detail == "" {
			detail = stdout
		}
		if detail == "" {
			detail = "(no output)"
		}
		return errProcess(fmt.Sprintf("taskkill failed for pid %d: %s", pid, detail))
	}
	return errProcess("Failed to run taskkill: " + err.Error())
}

func gracefulSignal(pid uint32, expectedExecutablePath string) error {
	consoleSignalMu.Lock()
	defer consoleSignalMu.Unlock()
	if consoleSignalInFlight[pid] {
		return nil
	}
	actual, ok := getProcessExecutablePath(pid)
	if !ok || actual == "" {
		return errProcess(fmt.Sprintf("Refusing to send CTRL+BREAK: executable path for PID %d cannot be resolved and identity cannot be revalidated", pid))
	}
	if !executablePathsMatch(normalizeExecutablePath(expectedExecutablePath), normalizeExecutablePath(actual)) {
		return errProcess(fmt.Sprintf("Refusing to send CTRL+BREAK: PID %d executable no longer matches the expected instance process", pid))
	}
	consoleSignalInFlight[pid] = true
	defer delete(consoleSignalInFlight, pid)

	_, _, _ = procFreeConsole.Call()
	ret, _, callErr := procAttachConsole.Call(uintptr(pid))
	if ret == 0 {
		return errProcess(fmt.Sprintf("Failed to attach to console of PID %d: %v", pid, callErr))
	}
	eventErr := windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, pid)
	_, _, _ = procFreeConsole.Call()
	if eventErr != nil {
		return errProcess(fmt.Sprintf("Failed to generate CTRL+BREAK event for process group %d: %v", pid, eventErr))
	}
	return nil
}
