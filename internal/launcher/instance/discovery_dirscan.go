package instance

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
)

// maxScanDepth is the maximum directory depth below each scan root.
const maxScanDepth = 3

var skippedScanDirs = map[string]struct{}{
	"node_modules":              {},
	".git":                      {},
	".svn":                      {},
	".hg":                       {},
	"target":                    {},
	"dist":                      {},
	"build":                     {},
	"out":                       {},
	"venv":                      {},
	".venv":                     {},
	"__pycache__":               {},
	".pytest_cache":             {},
	".mypy_cache":               {},
	".idea":                     {},
	".vscode":                   {},
	"AppData":                   {},
	"Windows":                   {},
	"Program Files":             {},
	"Program Files (x86)":       {},
	"$Recycle.Bin":              {},
	"System Volume Information": {},
}

func isSkippedDir(name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	_, skipped := skippedScanDirs[name]
	return skipped
}

// ValidateScanPaths trims, validates, canonicalizes, and deduplicates the
// user-configured directory-scan roots. Empty entries are skipped, while a
// missing path or a file is rejected rather than silently dropped.
func ValidateScanPaths(rawPaths []string) ([]string, error) {
	validated := make([]string, 0, len(rawPaths))
	seen := make(map[string]struct{}, len(rawPaths))
	for _, raw := range rawPaths {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		info, err := os.Stat(trimmed)
		if err != nil {
			return nil, apperr.Config("Scan directory does not exist: " + trimmed)
		}
		if !info.IsDir() {
			return nil, apperr.Config("Scan path is not a directory: " + trimmed)
		}
		absolute, err := filepath.Abs(trimmed)
		if err != nil {
			return nil, apperr.Config(fmt.Sprintf("Failed to resolve scan directory: %v", err))
		}
		canonical, err := filepath.EvalSymlinks(absolute)
		if err != nil {
			return nil, apperr.Config(fmt.Sprintf("Failed to resolve scan directory: %v", err))
		}
		value := normalizeCanonicalPath(canonical)
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		validated = append(validated, value)
	}
	return validated, nil
}

// normalizeCanonicalPath strips the Windows verbatim prefix so stored scan
// paths stay readable in the UI, matching the previous backend.
func normalizeCanonicalPath(path string) string {
	return strings.TrimPrefix(path, `\\?\`)
}

func resolveScanRoots(configured []string) []string {
	roots := make([]string, 0, len(configured))
	for _, raw := range configured {
		trimmed := strings.TrimSpace(raw)
		if trimmed != "" {
			roots = append(roots, trimmed)
		}
	}
	if len(roots) > 0 {
		return roots
	}
	if home, err := os.UserHomeDir(); err == nil {
		return []string{home}
	}
	return nil
}

func managedInstanceRoots() []string {
	dir, err := paths.DataDir()
	if err != nil {
		return nil
	}
	entries, err := os.ReadDir(filepath.Join(dir, "instances"))
	if err != nil {
		return nil
	}
	roots := make([]string, 0, len(entries))
	for _, entry := range entries {
		path := filepath.Join(dir, "instances", entry.Name())
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			continue
		}
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			path = resolved
		}
		roots = append(roots, normalizeCanonicalPath(path))
	}
	return roots
}

func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func scanRoot(root string) []string {
	candidates := make([]string, 0)
	var collect func(dir string, depth int)
	collect = func(dir string, depth int) {
		if depth > maxScanDepth {
			return
		}
		if isRegularFile(filepath.Join(dir, "data", "cmd_config.json")) {
			candidates = append(candidates, dir)
		}
		if depth == maxScanDepth {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, entry := range entries {
			if entry.Type()&os.ModeSymlink != 0 || !entry.IsDir() {
				continue
			}
			if isSkippedDir(entry.Name()) {
				continue
			}
			collect(filepath.Join(dir, entry.Name()), depth+1)
		}
	}
	collect(root, 0)
	return candidates
}

// validateCmdConfig validates that parsed content is an AstrBot config and
// returns the dashboard port (default 6185 when absent) plus enable switch.
// AstrBot's signature is a dashboard object carrying an `enable` boolean and
// a `username` field; files without these fields are other applications.
func validateCmdConfig(content string) (uint16, bool, bool) {
	text := strings.TrimPrefix(content, "\ufeff")
	var parsed map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &parsed); err != nil {
		return 0, false, false
	}
	rawDashboard, ok := parsed["dashboard"]
	if !ok {
		return 0, false, false
	}
	var dashboard map[string]json.RawMessage
	if err := json.Unmarshal(rawDashboard, &dashboard); err != nil || dashboard == nil {
		return 0, false, false
	}
	rawEnable, ok := dashboard["enable"]
	if !ok {
		return 0, false, false
	}
	var enabled *bool
	if err := json.Unmarshal(rawEnable, &enabled); err != nil || enabled == nil {
		return 0, false, false
	}
	if _, ok := dashboard["username"]; !ok {
		return 0, false, false
	}
	port := defaultWebuiPort
	if rawPort, ok := dashboard["port"]; ok {
		var parsedPort *uint16
		if err := json.Unmarshal(rawPort, &parsedPort); err != nil {
			return 0, false, false
		}
		if parsedPort != nil {
			port = *parsedPort
		}
	}
	return port, *enabled, true
}

// readDashboardConfig reads the dashboard port and enable switch from a
// deployment's data/cmd_config.json, falling back to defaults when the file
// is absent or not a valid AstrBot config.
func readDashboardConfig(deployment string) (uint16, bool) {
	content, err := os.ReadFile(filepath.Join(deployment, "data", "cmd_config.json"))
	if err != nil {
		return defaultWebuiPort, true
	}
	if port, enabled, ok := validateCmdConfig(string(content)); ok {
		return port, enabled
	}
	return defaultWebuiPort, true
}

// resolveDashboardURL builds the WebUI URL for a dashboard: nil when the
// dashboard is disabled, otherwise http://127.0.0.1:<port>.
func resolveDashboardURL(enabled bool, port uint16) *string {
	if !enabled {
		return nil
	}
	return discoveryStringPtr(fmt.Sprintf("http://127.0.0.1:%d", port))
}

type mainPyProcess struct {
	Executable  string
	CommandLine string
}

func parseMainPyProcesses(text string) []mainPyProcess {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil
	}
	type wireProcess struct {
		Executable  string `json:"e"`
		CommandLine string `json:"c"`
	}
	var items []wireProcess
	switch trimmed[0] {
	case '[':
		if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
			return nil
		}
	case '{':
		var single wireProcess
		if err := json.Unmarshal([]byte(trimmed), &single); err != nil {
			return nil
		}
		items = []wireProcess{single}
	default:
		return nil
	}
	processes := make([]mainPyProcess, 0, len(items))
	for _, item := range items {
		if item.CommandLine == "" {
			continue
		}
		processes = append(processes, mainPyProcess{Executable: item.Executable, CommandLine: item.CommandLine})
	}
	return processes
}

func readProcMainPy() []mainPyProcess {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	processes := make([]mainPyProcess, 0)
	for _, entry := range entries {
		name := entry.Name()
		if _, err := strconv.ParseUint(name, 10, 32); err != nil {
			continue
		}
		raw, err := os.ReadFile(filepath.Join("/proc", name, "cmdline"))
		if err != nil {
			continue
		}
		commandLine := strings.ReplaceAll(string(raw), "\x00", " ")
		if !strings.Contains(commandLine, "main.py") {
			continue
		}
		executable, _ := os.Readlink(filepath.Join("/proc", name, "exe"))
		processes = append(processes, mainPyProcess{Executable: executable, CommandLine: commandLine})
	}
	return processes
}

// mainPyProcesses snapshots running processes whose command line contains
// main.py, used as the dashboard-independent running-state signal.
func mainPyProcesses() []mainPyProcess {
	if runtime.GOOS == "windows" {
		powershell := locateProgram("powershell")
		if powershell == "" {
			return nil
		}
		output := runCapped(powershell,
			"-NoProfile", "-NonInteractive", "-Command",
			"Get-CimInstance Win32_Process | Where-Object { $_.CommandLine -like '*main.py*' } | Select-Object ProcessId,ExecutablePath,CommandLine | ConvertTo-Json -Compress -Depth 2")
		return parseMainPyProcesses(output)
	}
	return readProcMainPy()
}

func runsMainPy(dir string, processes []mainPyProcess) bool {
	dirLower := strings.ToLower(dir)
	for _, process := range processes {
		if strings.HasPrefix(strings.ToLower(process.Executable), dirLower) ||
			strings.Contains(strings.ToLower(process.CommandLine), dirLower) {
			return true
		}
	}
	return false
}

func buildInstanceWith(dir string, processes []mainPyProcess) *DiscoveredInstance {
	content, err := os.ReadFile(filepath.Join(dir, "data", "cmd_config.json"))
	if err != nil {
		return nil
	}
	port, enabled, ok := validateCmdConfig(string(content))
	if !ok {
		return nil
	}
	cleaned := filepath.Clean(dir)
	name := filepath.Base(cleaned)
	if name == "" || name == "." || name == string(filepath.Separator) {
		return nil
	}
	canonical := cleaned
	if resolved, err := filepath.EvalSymlinks(cleaned); err == nil {
		canonical = resolved
	}
	id := normalizeCanonicalPath(canonical)
	state := "stopped"
	if (enabled && verifyWebUI(port)) || runsMainPy(cleaned, processes) {
		state = "running"
	}
	return &DiscoveredInstance{
		Source: "dir_scan", ID: id, Name: name, WebuiURL: resolveDashboardURL(enabled, port), State: state,
		Capabilities: InstanceCapabilities{ReadOnly: true},
		Detail:       &DiscoveredDetail{Kind: "directory", Path: id},
	}
}
