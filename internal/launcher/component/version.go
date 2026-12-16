package component

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/platform"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

const probeTimeout = 3 * time.Second

var (
	versionCacheMu sync.Mutex
	versionCache   = map[string]*string{}
)

// CachedRuntimeVersion detects and caches a runtime version. A cached nil
// entry marks an executable whose version could not be detected.
func CachedRuntimeVersion(key string, probe func() *string) *string {
	versionCacheMu.Lock()
	if version, ok := versionCache[key]; ok {
		versionCacheMu.Unlock()
		return version
	}
	versionCacheMu.Unlock()

	detected := probe()

	versionCacheMu.Lock()
	versionCache[key] = detected
	versionCacheMu.Unlock()
	return detected
}

// InvalidateVersionCache drops all cached runtime versions after a component
// mutation.
func InvalidateVersionCache() {
	versionCacheMu.Lock()
	versionCache = map[string]*string{}
	versionCacheMu.Unlock()
}

// ProbeExeVersion runs `<exe> --version` with a bounded timeout and returns
// the trimmed stdout, or nil when the executable is missing, fails, or hangs.
func ProbeExeVersion(exe string) *string {
	if _, err := os.Stat(exe); err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "--version")
	platform.HideWindow(cmd)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	err := cmd.Run()
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			slog.Warn("Version probe timed out for " + redact.PathName(exe))
		} else {
			slog.Warn("Version probe exited with failure for " + redact.PathName(exe))
		}
		return nil
	}
	trimmed := strings.TrimSpace(stdout.String())
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// ParseVersionOutput strips a known banner prefix from version output.
func ParseVersionOutput(raw, prefix string) *string {
	trimmed := strings.TrimSpace(raw)
	version := strings.TrimSpace(strings.TrimPrefix(trimmed, prefix))
	if version == "" {
		return nil
	}
	return &version
}
