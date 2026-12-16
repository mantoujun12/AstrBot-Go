package process

import (
	"log/slog"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

const gracefulShutdownTimeout = 60 * time.Second

// Target identifies one process to shut down while validating identity.
type Target struct {
	PID            uint32
	ExecutablePath string
}

// IsProcessAlive reports whether a PID is still running.
func IsProcessAlive(pid uint32) bool {
	return isProcessAlive(pid)
}

func normalizeExecutablePath(path string) string {
	if resolved, err := resolveProcessExecutablePathNow(path); err == nil {
		return resolved
	}
	return path
}

// ResolveProcessExecutablePath resolves and normalizes a PID's executable
// path.
func ResolveProcessExecutablePath(pid uint32) (string, bool) {
	path, ok := getProcessExecutablePath(pid)
	if !ok || path == "" {
		return "", false
	}
	return normalizeExecutablePath(path), true
}

// IsExpectedProcessAlive reports whether pid is alive and still runs the
// expected executable.
func IsExpectedProcessAlive(pid uint32, expectedExecutablePath string) bool {
	if !isProcessAlive(pid) {
		return false
	}
	if !supportsExecutablePathCheck() {
		return true
	}
	actual, ok := getProcessExecutablePath(pid)
	if !ok || actual == "" {
		slog.Warn("Failed to resolve executable path for PID " + strconv.FormatUint(uint64(pid), 10) + ", treating as alive for monitoring")
		return true
	}
	return executablePathsMatch(normalizeExecutablePath(expectedExecutablePath), normalizeExecutablePath(actual))
}

// CanSignalExpectedProcess reports whether it is safe to signal pid.
func CanSignalExpectedProcess(pid uint32, expectedExecutablePath string) bool {
	if !isProcessAlive(pid) {
		return false
	}
	if !supportsExecutablePathCheck() {
		return true
	}
	actual, ok := getProcessExecutablePath(pid)
	if !ok || actual == "" {
		slog.Warn("Failed to resolve executable path for PID " + strconv.FormatUint(uint64(pid), 10) + ", skipping signal for safety")
		return false
	}
	return executablePathsMatch(normalizeExecutablePath(expectedExecutablePath), normalizeExecutablePath(actual))
}

// ForceKill terminates a process (and its tree where supported).
func ForceKill(pid uint32) error {
	if !isProcessAlive(pid) {
		slog.Debug("Process " + strconv.FormatUint(uint64(pid), 10) + " is not alive, skipping force kill")
		return nil
	}
	slog.Warn("Force killing PID " + strconv.FormatUint(uint64(pid), 10))
	return forceKill(pid)
}

// GracefulShutdown signals every target and force-kills survivors after the
// graceful timeout.
func GracefulShutdown(targets []Target) {
	failedSignal := make([]Target, 0)
	for _, target := range targets {
		if CanSignalExpectedProcess(target.PID, target.ExecutablePath) {
			if err := gracefulSignal(target.PID, target.ExecutablePath); err != nil {
				slog.Warn("Graceful signal failed for PID " + strconv.FormatUint(uint64(target.PID), 10) + ": " + err.Error() + ", will force kill immediately")
				failedSignal = append(failedSignal, target)
			}
		}
	}
	for _, target := range failedSignal {
		if CanSignalExpectedProcess(target.PID, target.ExecutablePath) {
			if err := ForceKill(target.PID); err != nil {
				slog.Error("Failed to force kill PID " + strconv.FormatUint(uint64(target.PID), 10) + ": " + err.Error())
			}
		}
	}
	successful := make([]Target, 0, len(targets))
	for _, target := range targets {
		failed := false
		for _, candidate := range failedSignal {
			if candidate.PID == target.PID {
				failed = true
				break
			}
		}
		if !failed {
			successful = append(successful, target)
		}
	}
	allExited := func() bool {
		for _, target := range successful {
			if IsExpectedProcessAlive(target.PID, target.ExecutablePath) {
				return false
			}
		}
		return true
	}
	if len(successful) == 0 || allExited() {
		return
	}
	deadline := time.Now().Add(gracefulShutdownTimeout)
	for time.Now().Before(deadline) {
		if allExited() {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	for _, target := range successful {
		if CanSignalExpectedProcess(target.PID, target.ExecutablePath) {
			slog.Warn("PID " + strconv.FormatUint(uint64(target.PID), 10) + " did not exit within 60s, force killing")
			if err := ForceKill(target.PID); err != nil {
				slog.Error("Failed to force kill PID " + strconv.FormatUint(uint64(target.PID), 10) + ": " + err.Error())
			}
		}
	}
}

// FindAvailablePort returns an OS-assigned free TCP port.
func FindAvailablePort() (uint16, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, apperr.Process("No available port found")
	}
	defer func() { _ = listener.Close() }()
	addr, ok := listener.Addr().(*net.TCPAddr)
	if !ok || addr.Port <= 0 {
		return 0, apperr.Process("No available port found")
	}
	return uint16(addr.Port), nil
}

// CheckPortAvailable verifies that host:port can be bound.
func CheckPortAvailable(host string, port uint16) error {
	host = strings.TrimSpace(host)
	if host == "" {
		host = "127.0.0.1"
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(int(port))))
	if err != nil {
		detail := strings.ToLower(err.Error())
		if strings.Contains(detail, "address already in use") || strings.Contains(detail, "only one usage of each socket address") {
			return apperr.PortOccupied(port)
		}
		return apperr.InvalidHost(host + ": " + err.Error())
	}
	_ = listener.Close()
	return nil
}

// errProcess wraps process errors with a path redacted from logs.
func errProcess(detail string) error {
	return apperr.Process(redact.Text(detail))
}
