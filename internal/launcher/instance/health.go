package instance

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/component"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/platform"
)

const (
	diskWarningBytes  = 1024 * 1024 * 1024
	diskCriticalBytes = platform.DiskCriticalBytes
	commandTimeout    = 15 * time.Second
	connectTimeout    = time.Second
)

const requirementsAuditScript = `
import importlib.metadata
import json
import sys

from pip._internal.network.session import PipSession
from pip._internal.req.req_file import parse_requirements
from pip._vendor.packaging.markers import default_environment
from pip._vendor.packaging.requirements import Requirement
from pip._vendor.packaging.utils import canonicalize_name

session = PipSession()
try:
    requirements = parse_requirements(sys.argv[1], session=session)
    installed = {
        canonicalize_name(distribution.metadata["Name"]): distribution.version
        for distribution in importlib.metadata.distributions()
        if distribution.metadata.get("Name")
    }
    missing = set()
    for parsed in requirements:
        if not parsed.requirement or parsed.constraint:
            continue
        requirement = Requirement(parsed.requirement)
        if requirement.marker and not requirement.marker.evaluate(default_environment()):
            continue
        version = installed.get(canonicalize_name(requirement.name))
        if version is None or (
            requirement.specifier
            and not requirement.specifier.contains(version, prereleases=True)
        ):
            missing.add(requirement.name)
    print(json.dumps(sorted(missing)))
finally:
    session.close()
`

// HealthGrade is the overall health result.
type HealthGrade string

const (
	HealthHealthy  HealthGrade = "healthy"
	HealthWarning  HealthGrade = "warning"
	HealthCritical HealthGrade = "critical"
)

// HealthCheckKey identifies one health check.
type HealthCheckKey string

const (
	HealthKeyPython        HealthCheckKey = "python"
	HealthKeyVenv          HealthCheckKey = "venv"
	HealthKeyDependencies  HealthCheckKey = "dependencies"
	HealthKeyPort          HealthCheckKey = "port"
	HealthKeyDiskSpace     HealthCheckKey = "disk_space"
	HealthKeyConfiguration HealthCheckKey = "configuration"
	HealthKeyWebui         HealthCheckKey = "webui"
)

// HealthCheckStatus is one check's outcome.
type HealthCheckStatus string

const (
	HealthStatusPass    HealthCheckStatus = "pass"
	HealthStatusWarning HealthCheckStatus = "warning"
	HealthStatusFail    HealthCheckStatus = "fail"
	HealthStatusSkipped HealthCheckStatus = "skipped"
)

// HealthCheck struct is the serialized health report entry.
type HealthCheck struct {
	Key        string  `json:"key"`
	Status     string  `json:"status"`
	DetailCode string  `json:"detail_code"`
	Value      *string `json:"value"`
}

// HealthReport is the instance health check response.
type HealthReport struct {
	Overall string        `json:"overall"`
	Checks  []HealthCheck `json:"checks"`
}

func newHealthCheck(key string, status string, detailCode string, value *string) HealthCheck {
	return HealthCheck{Key: key, Status: status, DetailCode: detailCode, Value: value}
}

func stringPtr(value string) *string { return &value }

type commandFailure int

const (
	commandOK commandFailure = iota
	commandUnavailable
	commandTimedOut
)

type commandOutput struct {
	stdout  []byte
	stderr  []byte
	success bool
}

func runHealthCommand(executable string, args ...string) (commandOutput, commandFailure) {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, args...)
	platform.HideWindow(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return commandOutput{}, commandTimedOut
	}
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			return commandOutput{}, commandUnavailable
		}
		return commandOutput{stdout: stdout.Bytes(), stderr: stderr.Bytes(), success: false}, commandOK
	}
	return commandOutput{stdout: stdout.Bytes(), stderr: stderr.Bytes(), success: true}, commandOK
}

func pythonVersionFromOutput(output commandOutput) *string {
	for _, bytes := range [][]byte{output.stdout, output.stderr} {
		for _, line := range strings.Split(string(bytes), "\n") {
			line = strings.TrimRight(line, "\r")
			if rest, found := strings.CutPrefix(line, "Python "); found {
				return &rest
			}
		}
	}
	return nil
}

func checkPythonHealth(version string) HealthCheck {
	executable, err := component.GetPythonForVersion(version)
	if err != nil {
		return newHealthCheck(string(HealthKeyPython), string(HealthStatusFail), "runtime_missing", nil)
	}
	output, failure := runHealthCommand(executable, "--version")
	if failure == commandOK && output.success {
		return newHealthCheck(string(HealthKeyPython), string(HealthStatusPass), "runtime_ready", pythonVersionFromOutput(output))
	}
	return newHealthCheck(string(HealthKeyPython), string(HealthStatusFail), "runtime_failed", nil)
}

func checkVenvHealth(instanceID string) HealthCheck {
	venvDir, err := paths.InstanceVenvDir(instanceID)
	if err != nil {
		return newHealthCheck(string(HealthKeyVenv), string(HealthStatusFail), "venv_missing", nil)
	}
	if info, statErr := os.Stat(venvDir); statErr != nil || !info.IsDir() {
		return newHealthCheck(string(HealthKeyVenv), string(HealthStatusFail), "venv_missing", nil)
	}
	executable := paths.VenvPython(venvDir)
	if info, statErr := os.Stat(executable); statErr != nil || info.IsDir() {
		return newHealthCheck(string(HealthKeyVenv), string(HealthStatusFail), "venv_missing", nil)
	}
	output, failure := runHealthCommand(executable, "--version")
	if failure == commandOK && output.success {
		return newHealthCheck(string(HealthKeyVenv), string(HealthStatusPass), "venv_ready", pythonVersionFromOutput(output))
	}
	return newHealthCheck(string(HealthKeyVenv), string(HealthStatusFail), "venv_failed", nil)
}

func dependencyCommandFailureCheck(failure commandFailure) (HealthCheck, bool) {
	switch failure {
	case commandTimedOut:
		return newHealthCheck(string(HealthKeyDependencies), string(HealthStatusWarning), "dependencies_timeout", nil), true
	case commandUnavailable:
		return newHealthCheck(string(HealthKeyDependencies), string(HealthStatusFail), "dependencies_check_failed", nil), true
	default:
		return HealthCheck{}, false
	}
}

func checkDependenciesHealth(instanceID string) HealthCheck {
	coreDir, err := paths.InstanceCoreDir(instanceID)
	if err != nil {
		return newHealthCheck(string(HealthKeyDependencies), string(HealthStatusFail), "dependencies_check_failed", nil)
	}
	requirementsPath := filepath.Join(coreDir, "requirements.txt")
	if info, statErr := os.Stat(requirementsPath); statErr != nil || info.IsDir() {
		return newHealthCheck(string(HealthKeyDependencies), string(HealthStatusFail), "requirements_missing", nil)
	}
	venvDir, err := paths.InstanceVenvDir(instanceID)
	if err != nil {
		return newHealthCheck(string(HealthKeyDependencies), string(HealthStatusSkipped), "venv_required", nil)
	}
	executable := paths.VenvPython(venvDir)
	if info, statErr := os.Stat(executable); statErr != nil || info.IsDir() {
		return newHealthCheck(string(HealthKeyDependencies), string(HealthStatusSkipped), "venv_required", nil)
	}

	pipOutput, failure := runHealthCommand(executable, "-m", "pip", "check")
	if check, stop := dependencyCommandFailureCheck(failure); stop {
		return check
	}
	diagnostics := string(pipOutput.stdout) + string(pipOutput.stderr)
	if strings.Contains(diagnostics, "No module named pip") {
		return newHealthCheck(string(HealthKeyDependencies), string(HealthStatusWarning), "pip_unavailable", nil)
	}
	pipIssueCount := 0
	if !pipOutput.success {
		for _, line := range strings.Split(diagnostics, "\n") {
			if strings.TrimSpace(line) != "" {
				pipIssueCount++
			}
		}
		if pipIssueCount == 0 {
			pipIssueCount = 1
		}
	}

	auditOutput, failure := runHealthCommand(executable, "-c", requirementsAuditScript, requirementsPath)
	if check, stop := dependencyCommandFailureCheck(failure); stop {
		return check
	}
	if !auditOutput.success {
		return newHealthCheck(string(HealthKeyDependencies), string(HealthStatusFail), "dependencies_check_failed", nil)
	}
	var missing []string
	if err := json.Unmarshal(auditOutput.stdout, &missing); err != nil {
		return newHealthCheck(string(HealthKeyDependencies), string(HealthStatusFail), "dependencies_check_failed", nil)
	}
	return dependencyCheckResult(pipIssueCount, len(missing))
}

func dependencyCheckResult(pipIssueCount, missingCount int) HealthCheck {
	issueCount := pipIssueCount
	if missingCount > issueCount {
		issueCount = missingCount
	}
	if issueCount > 0 {
		return newHealthCheck(string(HealthKeyDependencies), string(HealthStatusFail), "dependencies_issues", stringPtr(strconv.Itoa(issueCount)))
	}
	return newHealthCheck(string(HealthKeyDependencies), string(HealthStatusPass), "dependencies_ready", nil)
}

func localProbeIP(host string) (net.IP, bool) {
	trimmed := strings.TrimSpace(host)
	trimmed = strings.TrimPrefix(trimmed, "[")
	trimmed = strings.TrimSuffix(trimmed, "]")
	if trimmed == "" || strings.EqualFold(trimmed, "localhost") {
		return net.IPv4(127, 0, 0, 1), true
	}
	ip := net.ParseIP(trimmed)
	if ip == nil {
		return nil, false
	}
	if ip.IsLoopback() {
		return ip, true
	}
	if ip.IsUnspecified() {
		if ip.To4() != nil {
			return net.IPv4(127, 0, 0, 1), true
		}
		return net.IPv6loopback, true
	}
	return nil, false
}

func checkPortHealth(host string, port uint16, isRunning bool, isTransitioning bool) HealthCheck {
	if port == 0 {
		return newHealthCheck(string(HealthKeyPort), string(HealthStatusFail), "port_invalid", nil)
	}
	if isTransitioning {
		return newHealthCheck(string(HealthKeyPort), string(HealthStatusWarning), "port_check_failed", stringPtr(strconv.Itoa(int(port))))
	}
	probeIP, ok := localProbeIP(host)
	if !ok {
		return newHealthCheck(string(HealthKeyPort), string(HealthStatusWarning), "port_check_failed", stringPtr(strconv.Itoa(int(port))))
	}
	address := net.JoinHostPort(probeIP.String(), strconv.Itoa(int(port)))
	if isRunning {
		conn, err := net.DialTimeout("tcp", address, connectTimeout)
		if err == nil {
			_ = conn.Close()
			return newHealthCheck(string(HealthKeyPort), string(HealthStatusPass), "port_listening", stringPtr(strconv.Itoa(int(port))))
		}
		return newHealthCheck(string(HealthKeyPort), string(HealthStatusFail), "port_unreachable", stringPtr(strconv.Itoa(int(port))))
	}
	listener, err := net.Listen("tcp", address)
	if err == nil {
		_ = listener.Close()
		return newHealthCheck(string(HealthKeyPort), string(HealthStatusPass), "port_available", stringPtr(strconv.Itoa(int(port))))
	}
	if strings.Contains(strings.ToLower(err.Error()), "address already in use") || strings.Contains(strings.ToLower(err.Error()), "only one usage of each socket address") {
		return newHealthCheck(string(HealthKeyPort), string(HealthStatusFail), "port_occupied", stringPtr(strconv.Itoa(int(port))))
	}
	return newHealthCheck(string(HealthKeyPort), string(HealthStatusWarning), "port_check_failed", stringPtr(strconv.Itoa(int(port))))
}

func checkDiskSpaceHealth(instanceID string) HealthCheck {
	instanceDir, err := paths.InstanceDir(instanceID)
	if err != nil {
		return newHealthCheck(string(HealthKeyDiskSpace), string(HealthStatusWarning), "space_unavailable", nil)
	}
	available, err := platform.AvailableDiskBytes(instanceDir)
	if err != nil {
		return newHealthCheck(string(HealthKeyDiskSpace), string(HealthStatusWarning), "space_unavailable", nil)
	}
	value := stringPtr(strconv.FormatUint(available, 10))
	if available < diskCriticalBytes {
		return newHealthCheck(string(HealthKeyDiskSpace), string(HealthStatusFail), "space_critical", value)
	}
	if available < diskWarningBytes {
		return newHealthCheck(string(HealthKeyDiskSpace), string(HealthStatusWarning), "space_low", value)
	}
	return newHealthCheck(string(HealthKeyDiskSpace), string(HealthStatusPass), "space_sufficient", value)
}

func checkConfigurationHealth(instanceID string) HealthCheck {
	coreDir, err := paths.InstanceCoreDir(instanceID)
	if err != nil {
		return newHealthCheck(string(HealthKeyConfiguration), string(HealthStatusWarning), "config_missing", nil)
	}
	dataDir := filepath.Join(coreDir, "data")
	yamlPath := filepath.Join(dataDir, "config.yaml")
	cmdConfigPath := filepath.Join(dataDir, "cmd_config.json")
	found := false

	if _, err := os.Stat(yamlPath); err == nil {
		found = true
		content, readErr := os.ReadFile(yamlPath)
		valid := false
		if readErr == nil {
			var value map[string]any
			text := strings.TrimPrefix(string(content), "\uFEFF")
			valid = yaml.Unmarshal([]byte(text), &value) == nil && value != nil
		}
		if !valid {
			return newHealthCheck(string(HealthKeyConfiguration), string(HealthStatusFail), "config_invalid", nil)
		}
	}
	if _, err := os.Stat(cmdConfigPath); err == nil {
		found = true
		content, readErr := os.ReadFile(cmdConfigPath)
		valid := false
		if readErr == nil {
			text := strings.TrimPrefix(string(content), "\uFEFF")
			var value struct {
				Dashboard *struct {
					Enable *bool   `json:"enable"`
					Port   *uint16 `json:"port"`
				} `json:"dashboard"`
			}
			valid = json.Unmarshal([]byte(text), &value) == nil
		}
		if !valid {
			return newHealthCheck(string(HealthKeyConfiguration), string(HealthStatusFail), "config_invalid", nil)
		}
	}
	if found {
		return newHealthCheck(string(HealthKeyConfiguration), string(HealthStatusPass), "config_valid", nil)
	}
	return newHealthCheck(string(HealthKeyConfiguration), string(HealthStatusWarning), "config_missing", nil)
}

func checkWebuiHealth(host string, port uint16, isRunning bool, dashboardEnabled bool) HealthCheck {
	if !dashboardEnabled {
		return newHealthCheck(string(HealthKeyWebui), string(HealthStatusSkipped), "webui_disabled", nil)
	}
	if !isRunning {
		return newHealthCheck(string(HealthKeyWebui), string(HealthStatusSkipped), "webui_not_running", nil)
	}
	probeIP, ok := localProbeIP(host)
	if !ok {
		return newHealthCheck(string(HealthKeyWebui), string(HealthStatusWarning), "webui_host_unsupported", nil)
	}
	hostText := probeIP.String()
	if probeIP.To4() == nil {
		hostText = "[" + hostText + "]"
	}
	url := fmt.Sprintf("http://%s:%d/", hostText, port)
	client := &http.Client{
		Transport: &http.Transport{
			Proxy:       nil,
			DialContext: (&net.Dialer{Timeout: 2 * time.Second}).DialContext,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Timeout:       4 * time.Second,
	}
	resp, err := client.Get(url)
	if err != nil {
		return newHealthCheck(string(HealthKeyWebui), string(HealthStatusFail), "webui_unreachable", nil)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()
	if resp.StatusCode < 500 {
		return newHealthCheck(string(HealthKeyWebui), string(HealthStatusPass), "webui_reachable", stringPtr(strconv.Itoa(resp.StatusCode)))
	}
	return newHealthCheck(string(HealthKeyWebui), string(HealthStatusFail), "webui_unreachable", nil)
}

func overallHealthGrade(checks []HealthCheck) HealthGrade {
	hasWarning := false
	for _, check := range checks {
		if check.Status == string(HealthStatusFail) {
			return HealthCritical
		}
		if check.Status == string(HealthStatusWarning) {
			hasWarning = true
		}
	}
	if hasWarning {
		return HealthWarning
	}
	return HealthHealthy
}

// CheckInstanceHealth runs the full health check suite for an instance.
func CheckInstanceHealth(instanceID string, instance *config.InstanceConfig, runningPort *uint16, isTransitioning bool) HealthReport {
	effectivePort := instance.Port
	isRunning := runningPort != nil
	if runningPort != nil {
		effectivePort = *runningPort
	}
	dashboardEnabled := IsDashboardEnabled(instanceID)
	checks := []HealthCheck{
		checkPythonHealth(instance.Version),
		checkVenvHealth(instanceID),
		checkDependenciesHealth(instanceID),
		checkPortHealth(instance.Host, effectivePort, isRunning, isTransitioning),
		checkDiskSpaceHealth(instanceID),
		checkConfigurationHealth(instanceID),
		checkWebuiHealth(instance.Host, effectivePort, isRunning, dashboardEnabled),
	}
	return HealthReport{
		Overall: string(overallHealthGrade(checks)),
		Checks:  checks,
	}
}
