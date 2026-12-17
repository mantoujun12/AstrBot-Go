// Package lifecycle launches hosted AstrBot instance processes and waits for
// startup completion.
package lifecycle

import (
	"bufio"
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/component"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/desktop"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/events"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/instance"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/logbus"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/network"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/platform"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/proxy"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

const (
	startupTimeout          = 300 * time.Second
	defaultUsernameLabel    = "Initial username"
	defaultExpectedUsername = "astrbot"
	defaultPasswordLabel    = "Initial password"
)

var startupCompletionMarkers = []string{"AstrBot started.", "AstrBot 启动完成"}

func isStartupCompletionLog(line string) bool {
	for _, marker := range startupCompletionMarkers {
		if strings.Contains(line, marker) {
			return true
		}
	}
	return false
}

func cleanCredentialValue(raw string) (string, bool) {
	value := strings.TrimLeft(raw, " \t")
	for _, prefix := range []string{":", "："} {
		if rest, found := strings.CutPrefix(value, prefix); found {
			value = rest
			break
		}
	}
	fields := strings.Fields(value)
	if len(fields) == 0 {
		return "", false
	}
	token := strings.Trim(fields[0], "\"'`,\uFF0C\u3002;\uFF1B")
	if token == "" {
		return "", false
	}
	return token, true
}

func extractCredentialValue(line, label string) (string, bool) {
	index := strings.Index(line, label)
	if index < 0 {
		return "", false
	}
	return cleanCredentialValue(line[index+len(label):])
}

type defaultCredentialsDetected struct {
	Source      string `json:"source"`
	DisplayName string `json:"display_name"`
	Username    string `json:"username"`
	Password    string `json:"password"`
}

type credentialsDetector struct {
	username    string
	hasUsername bool
	password    string
	hasPassword bool
}

func (d *credentialsDetector) pushLine(source, displayName, line string) *defaultCredentialsDetected {
	if !d.hasUsername {
		if username, ok := extractCredentialValue(line, defaultUsernameLabel); ok && username == defaultExpectedUsername {
			d.username = username
			d.hasUsername = true
		}
	}
	if d.hasUsername && !d.hasPassword {
		if password, ok := extractCredentialValue(line, defaultPasswordLabel); ok {
			d.password = password
			d.hasPassword = true
		}
	}
	if !d.hasUsername || !d.hasPassword {
		return nil
	}
	result := &defaultCredentialsDetected{
		Source:      source,
		DisplayName: displayName,
		Username:    d.username,
		Password:    d.password,
	}
	d.hasUsername = false
	d.hasPassword = false
	return result
}

func setBaseEnv(cmd *exec.Cmd, updates map[string]string, remove ...string) {
	blocked := map[string]struct{}{}
	mark := func(key string) {
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		blocked[key] = struct{}{}
	}
	for _, key := range remove {
		mark(key)
	}
	for key := range updates {
		mark(key)
	}
	env := os.Environ()
	filtered := make([]string, 0, len(env)+len(updates))
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		lookup := key
		if runtime.GOOS == "windows" {
			lookup = strings.ToLower(key)
		}
		if _, skip := blocked[lookup]; skip {
			continue
		}
		filtered = append(filtered, entry)
	}
	for key, value := range updates {
		filtered = append(filtered, key+"="+value)
	}
	cmd.Env = filtered
}

func resolveChildExecutablePath(pid uint32) (string, error) {
	for range 10 {
		if path, ok := process.ResolveProcessExecutablePath(pid); ok {
			return path, nil
		}
		time.Sleep(30 * time.Millisecond)
	}
	slog.Error(fmt.Sprintf("Failed to resolve executable path for PID %d", pid))
	return "", apperr.Process(fmt.Sprintf("Failed to resolve executable path for PID %d", pid))
}

// LaunchInstance deploys an instance as a preflight, spawns its process, and
// waits for the startup completion marker.
func LaunchInstance(ctx context.Context, instanceID string) (process.LaunchResult, error) {
	if err := instance.ValidateInstanceID(instanceID); err != nil {
		return process.LaunchResult{}, err
	}
	slog.Debug("Starting instance " + instanceID)

	if err := instance.DeployInstance(ctx, instanceID); err != nil {
		return process.LaunchResult{}, err
	}
	dashboardEnabled := instance.IsDashboardEnabled(instanceID)

	if err := instance.EmitDeployProgress(instanceID, "start", "StartingInstance", 95); err != nil {
		return process.LaunchResult{}, err
	}

	coreDir, err := paths.InstanceCoreDir(instanceID)
	if err != nil {
		return process.LaunchResult{}, apperr.Io(err.Error())
	}
	venvDir, err := paths.InstanceVenvDir(instanceID)
	if err != nil {
		return process.LaunchResult{}, apperr.Io(err.Error())
	}
	venvPython := paths.VenvPython(venvDir)

	cfg, err := config.LoadConfig()
	if err != nil {
		return process.LaunchResult{}, err
	}
	manifest, err := config.LoadManifest()
	if err != nil {
		return process.LaunchResult{}, err
	}
	instanceConfig, ok := manifest.Instances[instanceID]
	if !ok {
		return process.LaunchResult{}, apperr.InstanceNotFound(instanceID)
	}
	defaultIndex := network.DefaultIndex(&cfg)
	var proxyVars []proxy.EnvVar
	if vars, proxyErr := proxy.BuildProxyEnvVars(&cfg); proxyErr != nil {
		slog.Warn("Failed to prepare proxy env for instance startup, fallback to no proxy: " + redact.Text(proxyErr.Error()))
	} else {
		proxyVars = vars
	}
	host := instance.NormalizeInstanceHost(instanceConfig.Host)
	var port uint16
	if instanceConfig.Port > 0 {
		if err := process.CheckPortAvailable(host, instanceConfig.Port); err != nil {
			return process.LaunchResult{}, err
		}
		port = instanceConfig.Port
	} else {
		port, err = process.FindAvailablePort()
		if err != nil {
			return process.LaunchResult{}, err
		}
	}

	mainPy := filepath.Join(coreDir, "main.py")
	if _, err := os.Stat(mainPy); err != nil {
		return process.LaunchResult{}, apperr.Io("Instance core main.py is missing: " + redact.PathName(coreDir))
	}

	nodeEnv := component.BuildNodejsEnvVars()
	if len(nodeEnv) > 0 {
		if _, err := component.GenerateShims(nodeEnv); err != nil {
			return process.LaunchResult{}, err
		}
	}
	newPath, err := component.BuildInstancePath(venvPython, cfg.IgnoreExternalPath)
	if err != nil {
		return process.LaunchResult{}, err
	}
	uvCacheDir, err := paths.UVCacheDir()
	if err != nil {
		return process.LaunchResult{}, apperr.Io(err.Error())
	}
	if err := os.MkdirAll(uvCacheDir, 0o755); err != nil {
		return process.LaunchResult{}, apperr.Io("Failed to create uv cache dir: " + err.Error())
	}
	sessionSecret, err := desktop.SecretForLaunch(instanceID)
	if err != nil {
		return process.LaunchResult{}, err
	}

	cmd := exec.Command(venvPython, mainPy)
	cmd.Dir = coreDir
	updates := map[string]string{
		"ASTRBOT_LAUNCHER":              "1",
		"DASHBOARD_HOST":                host,
		"DASHBOARD_PORT":                fmt.Sprintf("%d", port),
		"PYTHONUNBUFFERED":              "1",
		"PYTHONIOENCODING":              "utf-8",
		"VIRTUAL_ENV":                   venvDir,
		"PATH":                          newPath,
		"UV_NO_MANAGED_PYTHON":          "1",
		"UV_PYTHON_DOWNLOADS":           "never",
		"UV_PYTHON":                     venvPython,
		"UV_CACHE_DIR":                  uvCacheDir,
		"UV_DEFAULT_INDEX":              defaultIndex,
		desktop.DesktopManagedEnv:       "1",
		desktop.DesktopSessionSecretEnv: sessionSecret,
	}
	for _, variable := range nodeEnv {
		updates[variable.Key] = variable.Value
	}
	setBaseEnv(cmd, updates, "PYTHONHOME")
	proxy.ApplyProxyEnv(cmd, proxyVars)
	platform.HideWindow(cmd)
	platform.PrepareInstanceProcess(cmd)

	stdoutReader, stdoutWriter, err := os.Pipe()
	if err != nil {
		return process.LaunchResult{}, apperr.Io(err.Error())
	}
	stderrReader, stderrWriter, err := os.Pipe()
	if err != nil {
		_ = stdoutReader.Close()
		_ = stdoutWriter.Close()
		return process.LaunchResult{}, apperr.Io(err.Error())
	}
	cmd.Stdout = stdoutWriter
	cmd.Stderr = stderrWriter

	if err := cmd.Start(); err != nil {
		_ = stdoutReader.Close()
		_ = stdoutWriter.Close()
		_ = stderrReader.Close()
		_ = stderrWriter.Close()
		slog.Error("Failed to spawn instance " + instanceID + ": " + err.Error())
		return process.LaunchResult{}, apperr.Process("Failed to start instance: " + err.Error())
	}
	_ = stdoutWriter.Close()
	_ = stderrWriter.Close()
	pid := uint32(cmd.Process.Pid)

	ownership, launchExited, err := prepareInstanceOwnership(pid)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = stdoutReader.Close()
		_ = stderrReader.Close()
		slog.Error("Failed to prepare instance " + instanceID + ": " + err.Error())
		return process.LaunchResult{}, err
	}
	ownershipHandedOff := false
	defer func() {
		if !ownershipHandedOff {
			closeInstanceOwnership(ownership)
		}
	}()

	executablePath, err := resolveChildExecutablePath(pid)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = stdoutReader.Close()
		_ = stderrReader.Close()
		return process.LaunchResult{}, err
	}

	startupCh := make(chan struct{}, 1)
	exitCh := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		if launchExited != nil {
			launchExited.Store(true)
		}
		if err != nil {
			slog.Warn(fmt.Sprintf("Instance %s process exited: %v", instanceID, err))
		} else {
			slog.Info(fmt.Sprintf("Instance %s process exited (status: success)", instanceID))
		}
		exitCh <- err
	}()

	go func() {
		defer func() { _ = stderrReader.Close() }()
		scanner := bufio.NewScanner(stderrReader)
		scanner.Buffer(make([]byte, 64*1024), 1024*1024)
		for scanner.Scan() {
			line := strings.TrimRight(scanner.Text(), "\r")
			level := logbus.ClassifyLogLine(line, true)
			logbus.EmitLog(instanceID, level, line)
		}
	}()
	go func() {
		defer func() { _ = stdoutReader.Close() }()
		scanner := bufio.NewScanner(stdoutReader)
		scanner.Buffer(make([]byte, 64*1024), 1024*1024)
		started := false
		detector := &credentialsDetector{}
		for scanner.Scan() {
			line := strings.TrimRight(scanner.Text(), "\r")
			level := logbus.ClassifyLogLine(line, false)
			logbus.EmitLog(instanceID, level, line)
			if credentials := detector.pushLine(instanceID, instanceConfig.Name, line); credentials != nil {
				events.Emit("default-credentials-detected", credentials)
			}
			if !started && isStartupCompletionLog(line) {
				started = true
				startupCh <- struct{}{}
			}
		}
	}()

	timer := time.NewTimer(startupTimeout)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		if process.CanSignalExpectedProcess(pid, executablePath) {
			if err := process.ForceKill(pid); err != nil {
				slog.Warn("Failed to kill shutdown-cancelled instance " + instanceID + ": " + err.Error())
			}
		}
		slog.Warn("Instance " + instanceID + " startup cancelled: application is shutting down")
		return process.LaunchResult{}, apperr.Process(fmt.Sprintf("Cannot start instance %s: application is shutting down", instanceID))
	case <-startupCh:
		slog.Info(fmt.Sprintf("Instance %s started (pid: %d, port: %d)", instanceID, pid, port))
		if err := instance.EmitDeployProgress(instanceID, "done", "InstanceStarted", 100); err != nil {
			return process.LaunchResult{}, err
		}
		ownershipHandedOff = true
		return process.LaunchResult{
			PID:              pid,
			ExecutablePath:   executablePath,
			Port:             port,
			DashboardEnabled: dashboardEnabled,
			Ownership:        ownership,
			LaunchExited:     launchExited,
		}, nil
	case exitErr := <-exitCh:
		detail := "Instance exited before startup completed"
		if exitErr != nil {
			detail = fmt.Sprintf("Instance exited before startup completed (%v)", exitErr)
		}
		slog.Error("Instance " + instanceID + " failed to start: " + detail)
		return process.LaunchResult{}, apperr.Process(detail).WithLogTail(logbus.RecentTail(instanceID, logbus.DiagnosticTailLines))
	case <-timer.C:
		slog.Error(fmt.Sprintf("Instance %s startup timed out (%ds)", instanceID, int(startupTimeout.Seconds())))
		if process.CanSignalExpectedProcess(pid, executablePath) {
			if err := process.ForceKill(pid); err != nil {
				slog.Warn("Failed to kill timed-out instance " + instanceID + ": " + err.Error())
			}
		}
		return process.LaunchResult{}, apperr.StartupTimeout().WithLogTail(logbus.RecentTail(instanceID, logbus.DiagnosticTailLines))
	}
}
