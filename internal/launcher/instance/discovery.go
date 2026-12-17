package instance

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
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

const (
	defaultWebuiPort      uint16 = 6185
	discoveryCommandLimit        = 5 * time.Second
	discoveryConnectLimit        = time.Second
)

func discoveryStringPtr(value string) *string { return &value }

func webuiURL(host string, port uint16) *string {
	if host == "" {
		host = "127.0.0.1"
	}
	return discoveryStringPtr("http://" + net.JoinHostPort(host, strconv.Itoa(int(port))))
}

// verifyWebUI checks that an AstrBot dashboard is listening on the port: a
// TCP connect followed by an HTTP GET whose response looks like the
// AstrBot dashboard. A bare TCP probe would accept any unrelated listener.
func verifyWebUI(port uint16) bool {
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port)))
	conn, err := net.DialTimeout("tcp", address, discoveryConnectLimit)
	if err != nil {
		return false
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(discoveryConnectLimit))
	request := fmt.Sprintf("GET / HTTP/1.0\r\nHost: 127.0.0.1:%d\r\nConnection: close\r\n\r\n", port)
	if _, err := conn.Write([]byte(request)); err != nil {
		return false
	}
	response := make([]byte, 0, 1024)
	chunk := make([]byte, 1024)
	for len(response) < 16*1024 {
		read, readErr := conn.Read(chunk)
		if read > 0 {
			response = append(response, chunk[:read]...)
			if len(response) >= 16*1024 {
				break
			}
		}
		if readErr != nil || read == 0 {
			break
		}
	}
	text := string(response)
	headEnd := strings.Index(text, "\r\n\r\n")
	if headEnd < 0 {
		return false
	}
	head := text[:headEnd]
	body := strings.ToLower(text[headEnd+4:])
	statusLine := head
	if newline := strings.IndexByte(statusLine, '\n'); newline >= 0 {
		statusLine = statusLine[:newline]
	}
	fields := strings.Fields(statusLine)
	if len(fields) < 2 {
		return false
	}
	code, err := strconv.Atoi(fields[1])
	if err != nil || code < 200 || code >= 400 {
		return false
	}
	return strings.Contains(body, "astrbot")
}

func parseDockerRows(output string) []dockerContainerRow {
	rows := make([]dockerContainerRow, 0)
	for _, line := range strings.Split(output, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.SplitN(line, "\t", 5)
		take := func(index int) string {
			if index < len(fields) {
				return strings.TrimSpace(fields[index])
			}
			return ""
		}
		rows = append(rows, dockerContainerRow{
			ID:    take(0),
			Image: take(1),
			Names: take(2),
			Ports: take(3),
			State: take(4),
		})
	}
	return rows
}

type dockerContainerRow struct {
	ID    string
	Image string
	Names string
	Ports string
	State string
}

func dockerRowMatches(row dockerContainerRow) bool {
	if strings.Contains(row.Image, "soulter/astrbot") {
		return true
	}
	return strings.Contains(row.Image, "astrbot") && strings.Contains(row.Names, "astrbot")
}

func dockerHostPort(ports string, target uint16) (string, uint16, bool) {
	for _, entry := range strings.Split(ports, ",") {
		entry = strings.TrimSpace(entry)
		host, container, found := strings.Cut(entry, "->")
		if !found || !strings.HasPrefix(container, fmt.Sprintf("%d/", target)) {
			continue
		}
		address, portText := "127.0.0.1", host
		if colon := strings.LastIndex(host, ":"); colon >= 0 {
			address, portText = host[:colon], host[colon+1:]
		}
		port, err := strconv.ParseUint(portText, 10, 16)
		if err != nil {
			continue
		}
		switch address {
		case "0.0.0.0", "", "[::]":
			address = "127.0.0.1"
		}
		return address, uint16(port), true
	}
	return "", 0, false
}

func mapDockerState(state string) string {
	if strings.EqualFold(state, "running") {
		return "running"
	}
	return "stopped"
}

func parseUVToolList(listing string) (string, bool) {
	for _, line := range strings.Split(listing, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "astrbot") {
			continue
		}
		rest := trimmed[len("astrbot"):]
		if rest != "" {
			first, _ := utf8.DecodeRuneInString(rest)
			if !unicode.IsSpace(first) {
				continue
			}
		}
		version := strings.TrimLeft(strings.TrimSpace(rest), "v")
		return version, true
	}
	return "", false
}

func parseUVToolDirOutput(output string) (string, bool) {
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			return trimmed, true
		}
	}
	return "", false
}

func uvInstanceName(version string) string {
	if version == "" {
		return "AstrBot CLI"
	}
	return "AstrBot CLI (" + version + ")"
}

func runCapped(program string, args ...string) string {
	if !filepath.IsAbs(program) {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), discoveryCommandLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, args...)
	platform.HideWindow(cmd)
	output, err := cmd.Output()
	if err != nil {
		return ""
	}
	text := string(output)
	if strings.TrimSpace(text) == "" {
		return ""
	}
	return text
}

func comparablePath(path string) string {
	normalized := normalizeCanonicalPath(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(normalized)
	}
	return normalized
}

func pathHasPrefix(candidate, root string) bool {
	if candidate == root {
		return true
	}
	if root == "" {
		return false
	}
	prefix := root
	if !strings.HasSuffix(prefix, string(os.PathSeparator)) {
		prefix += string(os.PathSeparator)
	}
	if runtime.GOOS == "windows" {
		return strings.HasPrefix(strings.ToLower(candidate), strings.ToLower(prefix))
	}
	return strings.HasPrefix(candidate, prefix)
}

func isExecutableFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return info.Mode().Perm()&0o111 != 0
}

// findProgram resolves a fixed CLI name using only absolute PATH entries and
// rejects entries under the working directory (including symlinks into it),
// so a dropped-in executable is never run automatically.
func findProgram(name, pathList, cwd string) string {
	if cwd == "" {
		return ""
	}
	canonicalCwdRaw, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		return ""
	}
	canonicalCwd := comparablePath(canonicalCwdRaw)
	cwdComparable := comparablePath(cwd)
	executableName := name
	if runtime.GOOS == "windows" {
		executableName += ".exe"
	}
	for _, dir := range filepath.SplitList(pathList) {
		if dir == "" || !filepath.IsAbs(dir) {
			continue
		}
		candidate := filepath.Join(dir, executableName)
		if !isExecutableFile(candidate) || pathHasPrefix(comparablePath(dir), cwdComparable) {
			continue
		}
		canonicalDirRaw, err := filepath.EvalSymlinks(dir)
		if err != nil {
			continue
		}
		canonicalTargetRaw, err := filepath.EvalSymlinks(candidate)
		if err != nil {
			continue
		}
		canonicalDir := comparablePath(canonicalDirRaw)
		canonicalTarget := comparablePath(canonicalTargetRaw)
		if pathHasPrefix(canonicalDir, canonicalCwd) || pathHasPrefix(canonicalTarget, canonicalCwd) {
			continue
		}
		return candidate
	}
	return ""
}

func locateProgram(name string) string {
	cwd, err := os.Getwd()
	if err != nil {
		return ""
	}
	return findProgram(name, os.Getenv("PATH"), cwd)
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
	for _, row := range parseDockerRows(output) {
		if !dockerRowMatches(row) {
			continue
		}
		name := strings.Split(row.Names, ",")[0]
		instance := DiscoveredInstance{
			Source: "docker", ID: "docker:" + row.ID, Name: name, State: mapDockerState(row.State),
			Capabilities: InstanceCapabilities{ReadOnly: true},
		}
		if host, port, ok := dockerHostPort(row.Ports, defaultWebuiPort); ok {
			instance.WebuiURL = discoveryStringPtr(fmt.Sprintf("http://%s:%d", host, port))
			instance.Detail = &DiscoveredDetail{Kind: "docker", Host: host, Port: port}
		}
		result = append(result, instance)
	}
	return result
}

func discoverUVTool() []DiscoveredInstance {
	uv := locateProgram("uv")
	if uv == "" {
		return []DiscoveredInstance{}
	}
	version, installed := parseUVToolList(runCapped(uv, "tool", "list"))
	if !installed {
		return []DiscoveredInstance{}
	}
	deployment := ""
	hasDeployment := false
	if toolDir, ok := parseUVToolDirOutput(runCapped(uv, "tool", "dir")); ok {
		deployment = filepath.Join(toolDir, "astrbot")
		hasDeployment = true
	}
	port := defaultWebuiPort
	enabled := true
	if hasDeployment {
		port, enabled = readDashboardConfig(deployment)
	}
	state := "stopped"
	if enabled && verifyWebUI(port) {
		state = "running"
	}
	id := "uv-tool:" + version
	if hasDeployment {
		id = deployment
	}
	return []DiscoveredInstance{{
		Source: "uv_tool", ID: id, Name: uvInstanceName(version),
		WebuiURL: resolveDashboardURL(enabled, port), State: state,
		Capabilities: InstanceCapabilities{ReadOnly: true},
		Detail:       &DiscoveredDetail{Kind: "uv_tool", Version: version, Port: port},
	}}
}

func discoverDirScan(scanPaths []string) []DiscoveredInstance {
	roots := resolveScanRoots(scanPaths)
	managedRoots := managedInstanceRoots()
	processes := mainPyProcesses()
	seen := map[string]struct{}{}
	result := make([]DiscoveredInstance, 0)
	for _, root := range roots {
		for _, dir := range scanRoot(root) {
			canonical := dir
			if resolved, err := filepath.EvalSymlinks(dir); err == nil {
				canonical = resolved
			}
			key := normalizeCanonicalPath(canonical)
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			managed := false
			for _, managedRoot := range managedRoots {
				if pathHasPrefix(key, managedRoot) || pathHasPrefix(dir, managedRoot) {
					managed = true
					break
				}
			}
			if managed {
				continue
			}
			if discovered := buildInstanceWith(dir, processes); discovered != nil {
				result = append(result, *discovered)
			}
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}
