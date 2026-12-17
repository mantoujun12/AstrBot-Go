package instance

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateScanPathsRejectsMissingAndFilesAndDeduplicates(t *testing.T) {
	temp := t.TempDir()

	missing := filepath.Join(temp, "missing")
	if _, err := ValidateScanPaths([]string{missing}); err == nil {
		t.Fatal("missing scan path was accepted")
	}

	file := filepath.Join(temp, "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateScanPaths([]string{file}); err == nil {
		t.Fatal("file scan path was accepted")
	}

	canonical, err := filepath.EvalSymlinks(temp)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ValidateScanPaths([]string{temp, "  " + temp + "  ", ""})
	if err != nil {
		t.Fatal(err)
	}
	want := normalizeCanonicalPath(canonical)
	if len(got) != 1 || got[0] != want {
		t.Errorf("paths = %q, want [%q]", got, want)
	}
}

func writeScanConfig(t *testing.T, dir string, content string) {
	t.Helper()
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "cmd_config.json"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScanRootDepthAndSkipSemantics(t *testing.T) {
	root := t.TempDir()
	valid := `{"dashboard":{"enable":true,"username":"astrbot"}}`
	writeScanConfig(t, root, valid)
	writeScanConfig(t, filepath.Join(root, "a", "b", "deep3"), valid)
	writeScanConfig(t, filepath.Join(root, "a", "b", "c", "deep4"), valid)
	writeScanConfig(t, filepath.Join(root, "node_modules", "fake"), valid)
	writeScanConfig(t, filepath.Join(root, ".hidden"), valid)

	found := map[string]bool{}
	for _, dir := range scanRoot(root) {
		found[filepath.Base(dir)] = true
	}
	for _, name := range []string{filepath.Base(root), "deep3"} {
		if !found[name] {
			t.Errorf("expected %q in %v", name, found)
		}
	}
	for _, name := range []string{"deep4", "fake", ".hidden"} {
		if found[name] {
			t.Errorf("unexpected %q in %v", name, found)
		}
	}
}

func TestBuildInstanceDisabledDashboardAndProcessSignal(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "AstrBot")
	writeScanConfig(t, dir, `{"dashboard":{"enable":false,"username":"astrbot","port":6185}}`)

	inside := []mainPyProcess{{
		Executable:  filepath.Join(dir, ".venv", "bin", "python"),
		CommandLine: "python main.py",
	}}
	instance := buildInstanceWith(dir, inside)
	if instance == nil {
		t.Fatal("disabled dashboard instance was skipped")
	}
	if instance.WebuiURL != nil {
		t.Errorf("disabled dashboard got URL %q", *instance.WebuiURL)
	}
	if instance.State != "running" {
		t.Errorf("state = %q, want running from main.py process", instance.State)
	}
	if instance.Detail == nil || instance.Detail.Kind != "directory" || instance.Detail.Path != instance.ID {
		t.Errorf("detail = %+v", instance.Detail)
	}

	outside := []mainPyProcess{{
		Executable:  filepath.Join(t.TempDir(), "python"),
		CommandLine: "python main.py",
	}}
	stopped := buildInstanceWith(dir, outside)
	if stopped == nil || stopped.State != "stopped" {
		t.Errorf("unrelated main.py process changed state: %+v", stopped)
	}

	if got := parseMainPyProcesses(`[{"e":"C:/bots/.venv/python.exe","c":"python main.py"},{"e":"","c":""}]`); len(got) != 1 || got[0].CommandLine != "python main.py" {
		t.Errorf("parseMainPyProcesses array = %+v", got)
	}
	if got := parseMainPyProcesses(`{"e":"C:/bots/.venv/python.exe","c":"python main.py"}`); len(got) != 1 {
		t.Errorf("parseMainPyProcesses object = %+v", got)
	}
	if got := parseMainPyProcesses("not json"); len(got) != 0 {
		t.Errorf("parseMainPyProcesses garbage = %+v", got)
	}
}
