package instance

import (
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/secrets"
)

// InstanceStatus is the unified instance view sent to the frontend.
type InstanceStatus struct {
	ID                             string `json:"id"`
	Name                           string `json:"name"`
	State                          string `json:"state"`
	Port                           uint16 `json:"port"`
	Version                        string `json:"version"`
	DashboardEnabled               bool   `json:"dashboard_enabled"`
	PidTrackerNotAvailable         bool   `json:"pid_tracker_not_available"`
	ConfiguredHost                 string `json:"configured_host"`
	ConfiguredPort                 uint16 `json:"configured_port"`
	CheckUpdateEnabled             bool   `json:"check_update_enabled"`
	AutoRestartEnabled             bool   `json:"auto_restart_enabled"`
	AutoRestartMaxRetries          uint32 `json:"auto_restart_max_retries"`
	AutoRestartNotify              bool   `json:"auto_restart_notify"`
	DashboardCredentialsConfigured bool   `json:"dashboard_credentials_configured"`
	LastExitReason                 string `json:"last_exit_reason"`
	RestartAttempts                uint32 `json:"restart_attempts"`
	RestartsCompleted              uint32 `json:"restarts_completed"`
	StartedAtMs                    *int64 `json:"started_at_ms"`
}

type cmdConfig struct {
	Dashboard *struct {
		Enable *bool   `json:"enable"`
		Port   *uint16 `json:"port"`
	} `json:"dashboard"`
}

// NormalizeInstanceHost trims the configured host and falls back to the
// default loopback host when empty.
func NormalizeInstanceHost(host string) string {
	trimmed := strings.TrimSpace(host)
	if trimmed == "" {
		return config.DefaultInstanceHost
	}
	return trimmed
}

// IsDashboardEnabled reports whether an instance's dashboard is enabled.
// A missing cmd_config.json keeps the dashboard enabled.
func IsDashboardEnabled(instanceID string) bool {
	if ValidateInstanceID(instanceID) != nil {
		return false
	}
	coreDir, err := paths.InstanceCoreDir(instanceID)
	if err != nil {
		return false
	}
	configPath := filepath.Join(coreDir, "data", "cmd_config.json")
	content, err := os.ReadFile(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return true
		}
		slog.Warn("Failed to read cmd_config.json for instance " + instanceID + ": " + err.Error() + ", defaulting dashboard to disabled")
		return false
	}
	text := strings.TrimPrefix(string(content), "\uFEFF")
	var parsed cmdConfig
	if err := json.Unmarshal([]byte(text), &parsed); err != nil {
		slog.Warn("Failed to parse cmd_config.json for instance " + instanceID + ": " + err.Error() + ", defaulting dashboard to disabled")
		return false
	}
	return parsed.Dashboard != nil && parsed.Dashboard.Enable != nil && *parsed.Dashboard.Enable
}

// ListInstances merges manifest records with process manager runtime state.
func ListInstances(manager *process.ProcessManager, manifest *config.AppManifest) []InstanceStatus {
	var runtimeInfo map[string]process.InstanceRuntimeInfo
	var restartInfo map[string]process.RestartInfo
	if manager != nil {
		runtimeInfo = manager.GetRuntimeInfo()
		restartInfo = manager.GetRestartInfo()
	}
	ids := make([]string, 0, len(manifest.Instances))
	for id := range manifest.Instances {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	instances := make([]InstanceStatus, 0, len(ids))
	for _, id := range ids {
		instance := manifest.Instances[id]
		state := "stopped"
		port := instance.Port
		dashboardEnabled := IsDashboardEnabled(id)
		var startedAt *int64
		switch info := runtimeInfo[id]; info.Kind {
		case process.RuntimeStarting:
			state = "starting"
		case process.RuntimeLive:
			state = "running"
			port = info.Port
			dashboardEnabled = info.DashboardEnabled
			startedAt = info.StartedAtMs
		case process.RuntimeStopping:
			state = "stopping"
			port = info.Port
			dashboardEnabled = info.DashboardEnabled
			startedAt = info.StartedAtMs
		}
		restart := restartInfo[id]
		maxRetries := instance.AutoRestartMaxRetries
		if maxRetries < 1 {
			maxRetries = 1
		}
		passwordKey := secrets.InstanceDashboardPasswordKey(id)
		credentialsConfigured := strings.TrimSpace(instance.DashboardUsername) != "" &&
			secrets.HasSecret(passwordKey, instance.DashboardPassword)

		instances = append(instances, InstanceStatus{
			ID:                             id,
			Name:                           instance.Name,
			State:                          state,
			Port:                           port,
			Version:                        instance.Version,
			DashboardEnabled:               dashboardEnabled,
			PidTrackerNotAvailable:         !dashboardEnabled && runtime.GOOS == "windows",
			ConfiguredHost:                 NormalizeInstanceHost(instance.Host),
			ConfiguredPort:                 instance.Port,
			CheckUpdateEnabled:             instance.CheckUpdateEnabled,
			AutoRestartEnabled:             instance.AutoRestartEnabled,
			AutoRestartMaxRetries:          maxRetries,
			AutoRestartNotify:              instance.AutoRestartNotify,
			DashboardCredentialsConfigured: credentialsConfigured,
			LastExitReason:                 restart.LastExitReason,
			RestartAttempts:                restart.Attempts,
			RestartsCompleted:              restart.Completed,
			StartedAtMs:                    startedAt,
		})
	}
	return instances
}
