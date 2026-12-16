package instance

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/platform"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
)

type InstanceCapabilities struct {
	ReadOnly bool `json:"read_only"`
}

type DiscoveredDetail struct {
	Kind    string `json:"kind"`
	Host    string `json:"host,omitempty"`
	Port    uint16 `json:"port,omitempty"`
	Version string `json:"version,omitempty"`
	Path    string `json:"path,omitempty"`
}

type DiscoveredInstance struct {
	Source       string               `json:"source"`
	ID           string               `json:"id"`
	Name         string               `json:"name"`
	WebuiURL     *string              `json:"webui_url"`
	State        string               `json:"state"`
	Capabilities InstanceCapabilities `json:"capabilities"`
	Detail       *DiscoveredDetail    `json:"detail"`
}

type DiscoveredInstancesSnapshot struct {
	Sources   []SourceInfo         `json:"sources"`
	Instances []DiscoveredInstance `json:"instances"`
}

const defaultWebuiPort uint16 = 6185

func discoveryStringPtr(value string) *string { return &value }

func webuiURL(host string, port uint16) *string {
	if host == "" {
		host = "127.0.0.1"
	}
	return discoveryStringPtr("http://" + net.JoinHostPort(host, strconv.Itoa(int(port))))
}

func probePort(port uint16) bool {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port))), 500*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func readDashboardConfig(path string) (bool, uint16, bool) {
	content, err := os.ReadFile(path)
	if err != nil {
		return false, 0, false
	}
	content = []byte(strings.TrimPrefix(string(content), "\ufeff"))
	var parsed struct {
		Dashboard *struct {
			Enable *bool   `json:"enable"`
			Port   *uint16 `json:"port"`
		} `json:"dashboard"`
	}
	if err := json.Unmarshal(content, &parsed); err != nil || parsed.Dashboard == nil {
		return false, 0, false
	}
	enabled := true
	if parsed.Dashboard.Enable != nil {
		enabled = *parsed.Dashboard.Enable
	}
	port := defaultWebuiPort
	if parsed.Dashboard.Port != nil && *parsed.Dashboard.Port != 0 {
		port = *parsed.Dashboard.Port
	}
	return enabled, port, true
}

func runCapped(program string, args ...string) string {
	abs, err := filepath.Abs(program)
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, abs, args...)
	platform.HideWindow(cmd)
	output, err := cmd.Output()
	if err != nil {
		return ""
	}
	return string(output)
}

func locateProgram(name string) string {
	found, err := exec.LookPath(name)
	if err != nil {
		return ""
	}
	if !filepath.IsAbs(found) {
		return ""
	}
	return found
}

// DiscoverInstances runs every enabled discovery source.
func DiscoverInstances(manager *process.ProcessManager) (DiscoveredInstancesSnapshot, error) {
	manifest, err := config.LoadManifest()
	if err != nil {
		return DiscoveredInstancesSnapshot{}, err
	}
	cfg, err := config.LoadConfig()
	if err != nil {
		return DiscoveredInstancesSnapshot{}, err
	}
	sources := RegisteredSources()
	result := make([]DiscoveredInstance, 0)
	enabled := func(id string) bool {
		value, ok := cfg.InstanceSourceEnabled[id]
		return !ok || value
	}
	if enabled("launcher") {
		result = append(result, discoverLauncher(manager, &manifest)...)
	}
	if enabled("docker") {
		result = append(result, discoverDocker()...)
	}
	if enabled("uv_tool") {
		result = append(result, discoverUVTool()...)
	}
	if enabled("dir_scan") {
		result = append(result, discoverDirScan(cfg.InstanceScanPaths)...)
	}
	return DiscoveredInstancesSnapshot{Sources: sources, Instances: result}, nil
}

func discoverLauncher(manager *process.ProcessManager, manifest *config.AppManifest) []DiscoveredInstance {
	statuses := ListInstances(manager, manifest)
	result := make([]DiscoveredInstance, 0, len(statuses))
	for _, status := range statuses {
		var url *string
		if status.DashboardEnabled {
			url = webuiURL(NormalizeInstanceHost(status.ConfiguredHost), status.Port)
		}
		result = append(result, DiscoveredInstance{
			Source: "launcher", ID: status.ID, Name: status.Name, WebuiURL: url, State: status.State,
			Capabilities: InstanceCapabilities{ReadOnly: false}, Detail: nil,
		})
	}
	return result
}

func discoverDocker() []DiscoveredInstance {
	docker := locateProgram("docker")
	if docker == "" {
		return []DiscoveredInstance{}
	}
	output := runCapped(docker, "ps", "-a", "--format", "{{.ID}}\t{{.Image}}\t{{.Names}}\t{{.Ports}}\t{{.State}}")
	result := make([]DiscoveredInstance, 0)
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) < 5 {
			continue
		}
		id, image, names, ports, state := cols[0], cols[1], cols[2], cols[3], cols[4]
		lower := strings.ToLower(image + " " + names)
		if !strings.Contains(lower, "astrbot") {
			continue
		}
		name := names
		if idx := strings.Index(name, ","); idx >= 0 {
			name = name[:idx]
		}
		name = strings.TrimPrefix(name, "/")
		port := defaultWebuiPort
		if idx := strings.Index(ports, "->"); idx >= 0 {
			hostPart := ports[:idx]
			if colon := strings.LastIndex(hostPart, ":"); colon >= 0 {
				if parsed, err := strconv.ParseUint(strings.TrimSpace(hostPart[colon+1:]), 10, 16); err == nil {
					port = uint16(parsed)
				}
			}
		}
		running := strings.HasPrefix(strings.ToLower(state), "running")
		webState := "stopped"
		if running {
			webState = "running"
		}
		result = append(result, DiscoveredInstance{
			Source: "docker", ID: id, Name: name, WebuiURL: webuiURL("127.0.0.1", port), State: webState,
			Capabilities: InstanceCapabilities{ReadOnly: true},
			Detail:       &DiscoveredDetail{Kind: "docker", Host: "127.0.0.1", Port: port},
		})
	}
	return result
}

func discoverUVTool() []DiscoveredInstance {
	uv := locateProgram("uv")
	if uv == "" {
		return []DiscoveredInstance{}
	}
	listing := runCapped(uv, "tool", "list")
	version := ""
	for _, line := range strings.Split(listing, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "astrbot" || strings.HasPrefix(trimmed, "astrbot ") {
			fields := strings.Fields(trimmed)
			if len(fields) > 1 {
				version = fields[1]
			}
			break
		}
	}
	if version == "" {
		return []DiscoveredInstance{}
	}
	port := defaultWebuiPort
	if dirOut := runCapped(uv, "tool", "dir"); dirOut != "" {
		dir := strings.TrimSpace(dirOut)
		if enabled, cfgPort, ok := readDashboardConfig(filepath.Join(dir, "astrbot", "data", "cmd_config.json")); ok && enabled {
			port = cfgPort
		}
	}
	state := "stopped"
	if probePort(port) {
		state = "running"
	}
	return []DiscoveredInstance{{
		Source: "uv_tool", ID: "uv-tool:astrbot", Name: "astrbot", WebuiURL: webuiURL("127.0.0.1", port), State: state,
		Capabilities: InstanceCapabilities{ReadOnly: true},
		Detail:       &DiscoveredDetail{Kind: "uv_tool", Version: version, Port: port},
	}}
}

func discoverDirScan(scanPaths []string) []DiscoveredInstance {
	roots := make([]string, 0)
	for _, raw := range scanPaths {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		roots = append(roots, trimmed)
	}
	if len(roots) == 0 {
		if home, err := os.UserHomeDir(); err == nil {
			roots = []string{home}
		}
	}
	managedRoots := make([]string, 0)
	if dir, err := paths.DataDir(); err == nil {
		managedRoots = append(managedRoots, filepath.Clean(filepath.Join(dir, "instances")))
	}
	seen := map[string]struct{}{}
	result := make([]DiscoveredInstance, 0)
	for _, root := range roots {
		base := filepath.Clean(root)
		filepath.WalkDir(base, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return nil
			}
			if !entry.IsDir() {
				return nil
			}
			if path != base {
				name := entry.Name()
				if strings.HasPrefix(name, ".") || name == "node_modules" || name == "__pycache__" || name == ".git" {
					return filepath.SkipDir
				}
				rel, err := filepath.Rel(base, path)
				if err == nil && len(strings.Split(filepath.ToSlash(rel), "/")) > 4 {
					return filepath.SkipDir
				}
			}
			clean := filepath.Clean(path)
			for _, managed := range managedRoots {
				if strings.HasPrefix(clean, managed+string(os.PathSeparator)) || clean == managed {
					return filepath.SkipDir
				}
			}
			enabled, port, ok := readDashboardConfig(filepath.Join(clean, "data", "cmd_config.json"))
			if !ok {
				return nil
			}
			canonical := clean
			if resolved, err := filepath.EvalSymlinks(clean); err == nil {
				canonical = resolved
			}
			key := normalizeCanonicalPath(canonical)
			if _, exists := seen[key]; exists {
				return nil
			}
			seen[key] = struct{}{}
			state := "stopped"
			if enabled && probePort(port) {
				state = "running"
			}
			var url *string
			if enabled {
				url = webuiURL("127.0.0.1", port)
			}
			result = append(result, DiscoveredInstance{
				Source: "dir_scan", ID: canonical, Name: filepath.Base(clean), WebuiURL: url, State: state,
				Capabilities: InstanceCapabilities{ReadOnly: true},
				Detail:       &DiscoveredDetail{Kind: "directory", Path: canonical},
			})
			return nil
		})
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}
