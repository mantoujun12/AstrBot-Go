package instance

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestValidateCmdConfigRequiresAstrBotSignature(t *testing.T) {
	valid := `{"dashboard":{"enable":true,"username":"astrbot","password":"x","port":6185}}`
	cases := []struct {
		name    string
		content string
		port    uint16
		enabled bool
		ok      bool
	}{
		{"valid", valid, 6185, true, true},
		{"default port", `{"dashboard":{"enable":true,"username":"x"}}`, 6185, true, true},
		{"disabled", `{"dashboard":{"enable":false,"username":"x","port":7000}}`, 7000, false, true},
		{"bom", "\ufeff" + valid, 6185, true, true},
		{"missing dashboard", `{"other":1}`, 0, false, false},
		{"missing enable", `{"dashboard":{"port":1,"username":"x"}}`, 0, false, false},
		{"null enable", `{"dashboard":{"enable":null,"username":"x"}}`, 0, false, false},
		{"missing username", `{"dashboard":{"enable":true,"port":1}}`, 0, false, false},
		{"invalid json", "not json", 0, false, false},
	}
	for _, tc := range cases {
		port, enabled, ok := validateCmdConfig(tc.content)
		if ok != tc.ok || (ok && (port != tc.port || enabled != tc.enabled)) {
			t.Errorf("%s: got (%d, %v, %v), want (%d, %v, %v)", tc.name, port, enabled, ok, tc.port, tc.enabled, tc.ok)
		}
	}
}

func TestReadDashboardConfigFallsBackToDefaults(t *testing.T) {
	port, enabled := readDashboardConfig(filepath.Join(t.TempDir(), "missing"))
	if port != defaultWebuiPort || !enabled {
		t.Errorf("missing config = (%d, %v), want (%d, true)", port, enabled, defaultWebuiPort)
	}
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "cmd_config.json"), []byte(`{"other":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	port, enabled = readDashboardConfig(dir)
	if port != defaultWebuiPort || !enabled {
		t.Errorf("invalid config = (%d, %v), want defaults", port, enabled)
	}
}

func TestFindProgramRejectsRelativeWorkingDirectoryAndSymlinkEntries(t *testing.T) {
	root := t.TempDir()
	cwd := filepath.Join(root, "cwd")
	installed := filepath.Join(root, "installed")
	symlinkDir := filepath.Join(root, "symlink")
	for _, dir := range []string{cwd, installed, symlinkDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	filename := "docker"
	if runtime.GOOS == "windows" {
		filename = "docker.exe"
	}
	writeExecutable := func(path string) {
		if err := os.WriteFile(path, nil, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	writeExecutable(filepath.Join(cwd, filename))
	writeExecutable(filepath.Join(installed, filename))
	if err := os.Symlink(filepath.Join(cwd, filename), filepath.Join(symlinkDir, filename)); err == nil {
		defer func() { _ = os.Remove(filepath.Join(symlinkDir, filename)) }()
	} else if runtime.GOOS != "windows" {
		t.Log("symlink unavailable:", err)
	}

	separator := string(os.PathListSeparator)
	pathList := strings.Join([]string{"", ".." + string(os.PathSeparator) + "installed", cwd, symlinkDir}, separator)
	if rejected := findProgram("docker", pathList, cwd); rejected != "" {
		t.Fatalf("unsafe PATH entries resolved to %q", rejected)
	}
	pathList += separator + installed
	selected := findProgram("docker", pathList, cwd)
	if selected != filepath.Join(installed, filename) {
		t.Fatalf("selected = %q, want %q", selected, filepath.Join(installed, filename))
	}
}

func TestDockerRowMatchingAndHostPort(t *testing.T) {
	rows := parseDockerRows("a1\tm.daocloud.io/docker.io/soulter/astrbot:latest\tastrbot-web\t0.0.0.0:6185->6185/tcp\trunning\nb2\tnginx:latest\tastrbot-proxy\t80/tcp\texited\n")
	if len(rows) != 2 || rows[0].ID != "a1" || rows[1].State != "exited" {
		t.Fatalf("rows = %+v", rows)
	}
	if !dockerRowMatches(rows[0]) {
		t.Error("official image row rejected")
	}
	if dockerRowMatches(rows[1]) {
		t.Error("unrelated image with astrbot name accepted")
	}
	if !dockerRowMatches(dockerContainerRow{Image: "registry.local/astrbot:dev", Names: "astrbot-1"}) {
		t.Error("custom image plus matching name rejected")
	}
	portCases := []struct {
		ports string
		host  string
		port  uint16
		ok    bool
	}{
		{"0.0.0.0:6185->6185/tcp, [::]:6185->6185/tcp", "127.0.0.1", 6185, true},
		{"0.0.0.0:7000->6185/tcp", "127.0.0.1", 7000, true},
		{"192.168.1.7:6185->6185/tcp", "192.168.1.7", 6185, true},
		{"6185/tcp", "", 0, false},
		{"0.0.0.0:8080->8080/tcp", "", 0, false},
	}
	for _, tc := range portCases {
		host, port, ok := dockerHostPort(tc.ports, defaultWebuiPort)
		if ok != tc.ok || (ok && (host != tc.host || port != tc.port)) {
			t.Errorf("dockerHostPort(%q) = (%q, %d, %v), want (%q, %d, %v)", tc.ports, host, port, ok, tc.host, tc.port, tc.ok)
		}
	}
	if mapDockerState("RUNNING") != "running" || mapDockerState("paused") != "stopped" {
		t.Error("docker state mapping mismatch")
	}
}

func TestUVToolListParsingAndMetadata(t *testing.T) {
	cases := []struct {
		listing string
		version string
		ok      bool
	}{
		{"astrbot v4.29.4\n- astrbot\n- astrbot-cli\n\nruff v0.1.0\n", "4.29.4", true},
		{"astrbot v0.1.2", "0.1.2", true},
		{"astrbot-dev v1.0.0\n", "", false},
		{"ruff v0.1.0\n- ruff\n", "", false},
		{"", "", false},
	}
	for _, tc := range cases {
		version, ok := parseUVToolList(tc.listing)
		if ok != tc.ok || version != tc.version {
			t.Errorf("parseUVToolList(%q) = (%q, %v), want (%q, %v)", tc.listing, version, ok, tc.version, tc.ok)
		}
	}
	if uvInstanceName("4.29.4") != "AstrBot CLI (4.29.4)" || uvInstanceName("") != "AstrBot CLI" {
		t.Error("uv instance name mismatch")
	}
}
