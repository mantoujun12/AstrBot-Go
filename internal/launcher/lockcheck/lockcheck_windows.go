//go:build windows

package lockcheck

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/i18n"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

const (
	errorMoreData           = 234
	errorMaxSessionsReached = 1752
	cchRMSessionKey         = 32
	rmGetListMaxRetries     = 4
)

var (
	rstrtmgr               = syscall.NewLazyDLL("rstrtmgr.dll")
	procRmStartSession     = rstrtmgr.NewProc("RmStartSession")
	procRmEndSession       = rstrtmgr.NewProc("RmEndSession")
	procRmRegisterResource = rstrtmgr.NewProc("RmRegisterResources")
	procRmGetList          = rstrtmgr.NewProc("RmGetList")
)

type rmUniqueProcess struct {
	ProcessID        uint32
	ProcessStartTime [2]uint32
}

type rmProcessInfo struct {
	Process          rmUniqueProcess
	AppName          [256]uint16
	ServiceShortName [64]uint16
	ApplicationType  int32
	AppStatus        uint32
	TSSessionID      uint32
	Restartable      int32
}

type lockingProcessInfo struct {
	pid              uint32
	appName          string
	serviceShortName string
	executablePath   string
}

type rmQueryError struct {
	kind string
	code uint32
	text string
}

func (e *rmQueryError) Error() string { return e.text }

func rmError(kind string, code uint32) *rmQueryError {
	switch kind {
	case "max_sessions":
		return &rmQueryError{kind: kind, code: code, text: "Restart Manager session limit reached; too many concurrent sessions"}
	case "start":
		return &rmQueryError{kind: kind, code: code, text: fmt.Sprintf("failed to start Restart Manager session (code=%d)", code)}
	case "register":
		return &rmQueryError{kind: kind, code: code, text: fmt.Sprintf("failed to register Restart Manager resources (code=%d)", code)}
	case "get_list":
		return &rmQueryError{kind: kind, code: code, text: fmt.Sprintf("failed to query Restart Manager list (code=%d)", code)}
	default:
		return &rmQueryError{kind: kind, code: code, text: "Restart Manager list kept changing; retry limit exceeded"}
	}
}

func collectFilesForLockCheck(dir string) ([]string, error) {
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return []string{}, nil
	}
	useWhitelist := false
	if cfg, err := config.LoadConfig(); err == nil {
		useWhitelist = cfg.LockCheckExtensionWhitelist
	}
	whitelist := map[string]bool{
		"py": true, "js": true, "ts": true, "db": true, "db-shm": true, "db-wal": true,
		"json": true, "md": true, "html": true, "sh": true, "ps1": true, "bat": true,
		"cmd": true, "fish": true,
	}
	skipDirs := map[string]bool{".git": true, "node_modules": true, "dist": true, "__pycache__": true}
	files := make([]string, 0)
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if skipDirs[entry.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
		if useWhitelist {
			if whitelist[ext] {
				files = append(files, path)
			}
		} else if ext != "pyc" {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, apperr.Io(err.Error())
	}
	return files, nil
}

func getProcessExecutablePath(pid uint32) string {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer func() { _ = windows.CloseHandle(handle) }()
	buffer := make([]uint16, 32768)
	size := uint32(len(buffer))
	if err := windows.QueryFullProcessImageName(handle, 0, &buffer[0], &size); err != nil {
		return ""
	}
	return syscall.UTF16ToString(buffer[:size])
}

func getProcessesLockingFiles(filePaths []string) ([]lockingProcessInfo, error) {
	if len(filePaths) == 0 {
		return []lockingProcessInfo{}, nil
	}
	var sessionHandle uint32
	var sessionKey [cchRMSessionKey + 1]uint16
	startResult, _, _ := procRmStartSession.Call(
		uintptr(unsafe.Pointer(&sessionHandle)),
		0,
		uintptr(unsafe.Pointer(&sessionKey[0])),
	)
	if startResult != 0 {
		if startResult == errorMaxSessionsReached {
			return nil, rmError("max_sessions", uint32(startResult))
		}
		return nil, rmError("start", uint32(startResult))
	}
	defer func() {
		_, _, _ = procRmEndSession.Call(uintptr(sessionHandle))
	}()

	widePaths := make([][]uint16, 0, len(filePaths))
	for _, path := range filePaths {
		wide, err := windows.UTF16FromString(path)
		if err != nil {
			continue
		}
		widePaths = append(widePaths, wide)
	}
	pathPtrs := make([]*uint16, 0, len(widePaths))
	for i := range widePaths {
		pathPtrs = append(pathPtrs, &widePaths[i][0])
	}
	if len(pathPtrs) == 0 {
		return []lockingProcessInfo{}, nil
	}
	registerResult, _, _ := procRmRegisterResource.Call(
		uintptr(sessionHandle),
		uintptr(len(pathPtrs)),
		uintptr(unsafe.Pointer(&pathPtrs[0])),
		0, 0, 0, 0,
	)
	if registerResult != 0 {
		return nil, rmError("register", uint32(registerResult))
	}

	var rebootReasons uint32
	var processes []rmProcessInfo
	for attempt := range rmGetListMaxRetries {
		var needed uint32
		var count uint32
		first, _, _ := procRmGetList.Call(
			uintptr(sessionHandle),
			uintptr(unsafe.Pointer(&needed)),
			uintptr(unsafe.Pointer(&count)),
			0,
			uintptr(unsafe.Pointer(&rebootReasons)),
		)
		if first == 0 {
			processes = nil
			break
		}
		if first != errorMoreData {
			return nil, rmError("get_list", uint32(first))
		}
		if needed == 0 {
			processes = nil
			break
		}
		processes = make([]rmProcessInfo, needed)
		count = needed
		second, _, _ := procRmGetList.Call(
			uintptr(sessionHandle),
			uintptr(unsafe.Pointer(&needed)),
			uintptr(unsafe.Pointer(&count)),
			uintptr(unsafe.Pointer(&processes[0])),
			uintptr(unsafe.Pointer(&rebootReasons)),
		)
		if second == 0 {
			processes = processes[:count]
			break
		}
		if second != errorMoreData {
			return nil, rmError("get_list", uint32(second))
		}
		if attempt == rmGetListMaxRetries-1 {
			return nil, rmError("retry_exceeded", 0)
		}
	}

	seen := make(map[uint32]bool)
	result := make([]lockingProcessInfo, 0, len(processes))
	for _, process := range processes {
		pid := process.Process.ProcessID
		if pid == 0 || seen[pid] {
			continue
		}
		seen[pid] = true
		result = append(result, lockingProcessInfo{
			pid:              pid,
			appName:          utf16ZToString(process.AppName[:]),
			serviceShortName: utf16ZToString(process.ServiceShortName[:]),
			executablePath:   getProcessExecutablePath(pid),
		})
	}
	return result, nil
}

func utf16ZToString(buffer []uint16) string {
	length := len(buffer)
	for i, char := range buffer {
		if char == 0 {
			length = i
			break
		}
	}
	return syscall.UTF16ToString(buffer[:length])
}

func formatLockingProcess(process lockingProcessInfo) string {
	labels := make([]string, 0, 2)
	if process.executablePath != "" {
		labels = append(labels, redact.PathName(process.executablePath))
	} else if process.appName != "" {
		labels = append(labels, process.appName)
	}
	if process.serviceShortName != "" {
		labels = append(labels, "service: "+process.serviceShortName)
	}
	if len(labels) == 0 {
		return fmt.Sprintf("PID %d", process.pid)
	}
	return fmt.Sprintf("PID %d (%s)", process.pid, strings.Join(labels, ", "))
}

func ensureTargetNotLocked(targetFiles []string) error {
	processes, err := getProcessesLockingFiles(targetFiles)
	if err != nil {
		slog.Warn("Failed to query locking processes: " + err.Error())
		locale := i18n.Current()
		detail := locale.LockCheckFailed()
		if rmErr, ok := err.(*rmQueryError); ok && rmErr.kind == "max_sessions" {
			detail = locale.LockCheckMaxSessions()
		}
		payload := map[string]string{
			"detail":       detail,
			"reason":       "check_failed",
			"can_continue": "true",
			"query_error":  err.Error(),
		}
		if rmErr, ok := err.(*rmQueryError); ok && rmErr.kind == "max_sessions" {
			payload["check_failure_kind"] = "max_sessions_reached"
		}
		return apperr.New(apperr.CodeProcessLocking, payload)
	}
	if len(processes) == 0 {
		return nil
	}
	items := make([]string, 0, len(processes))
	for _, process := range processes {
		items = append(items, formatLockingProcess(process))
	}
	slog.Warn("Target files are locked by: " + strings.Join(items, "；"))
	encoded, _ := json.Marshal(items)
	return apperr.New(apperr.CodeProcessLocking, map[string]string{
		"detail":            i18n.Current().LockTargetLocked(),
		"reason":            "locked",
		"can_continue":      "false",
		"locking_processes": string(encoded),
	})
}
