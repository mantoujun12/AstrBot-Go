package instance

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
)

func TestValidateInstanceIDRejectsAliasesAndSeparators(t *testing.T) {
	for _, id := range []string{"main", "盘.符", "a-b_c"} {
		if err := ValidateInstanceID(id); err != nil {
			t.Errorf("ValidateInstanceID(%q) = %v, want nil", id, err)
		}
	}
	for _, id := range []string{"", "..", ". ", " ", "a/b", `a\b`, "a:b", "a\x00b"} {
		if err := ValidateInstanceID(id); err == nil {
			t.Errorf("ValidateInstanceID(%q) = nil, want error", id)
		}
	}
}

func TestNewInstanceIDFormats(t *testing.T) {
	short, err := NewInstanceID(true)
	if err != nil {
		t.Fatal(err)
	}
	if len(short) != InstanceIDLength {
		t.Errorf("short id length = %d, want %d", len(short), InstanceIDLength)
	}
	for _, r := range short {
		if r < '0' || (r > '9' && r < 'a') || r > 'z' {
			t.Errorf("short id %q contains invalid rune %q", short, r)
		}
	}

	long, err := NewInstanceID(false)
	if err != nil {
		t.Fatal(err)
	}
	if len(long) != 36 || long[8] != '-' || long[13] != '-' || long[18] != '-' || long[23] != '-' {
		t.Errorf("UUID id %q has the wrong shape", long)
	}
	if long[14] != '4' {
		t.Errorf("UUID id %q is not version 4", long)
	}
}

func TestDefaultInstanceNameUsesFirstEightCharacters(t *testing.T) {
	if got := defaultInstanceName("abcdefghijk"); got != "Rev abcdefgh" {
		t.Errorf("defaultInstanceName = %q", got)
	}
	if got := defaultInstanceName("short"); got != "Rev short" {
		t.Errorf("defaultInstanceName = %q", got)
	}
}

func TestReadPyprojectVersionPrefixesVPrefix(t *testing.T) {
	dir := t.TempDir()
	core := filepath.Join(dir, "core")
	if err := os.MkdirAll(core, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(content string) {
		if err := os.WriteFile(filepath.Join(core, "pyproject.toml"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("[project]\nversion = \"4.29.4\"\n")
	if got, ok := readPyprojectVersion(dir); !ok || got != "v4.29.4" {
		t.Errorf("version = %q, ok = %v", got, ok)
	}
	write("[project]\nversion = \"v4.29.4\"\n")
	if got, ok := readPyprojectVersion(dir); !ok || got != "v4.29.4" {
		t.Errorf("version = %q, ok = %v", got, ok)
	}
	write("[project]\nname = \"astrbot\"\n")
	if got, ok := readPyprojectVersion(dir); ok {
		t.Errorf("missing version resolved to %q", got)
	}
	write("not toml ===")
	if got, ok := readPyprojectVersion(dir); ok {
		t.Errorf("invalid TOML resolved to %q", got)
	}
}

func TestMergeRecoveredInstancesKeepsSavedCredentials(t *testing.T) {
	existing := map[string]config.InstanceConfig{
		"keep": {Name: "saved", DashboardUsername: "admin", DashboardPassword: "secret"},
		"gone": {Name: "removed", DashboardUsername: "ghost", DashboardPassword: "gone"},
	}
	recovered := map[string]config.InstanceConfig{
		"keep": {Name: "Rev keep"},
		"new":  {Name: "Rev new"},
	}
	merged := mergeRecoveredInstances(recovered, existing)
	if len(merged) != 2 {
		t.Fatalf("merged len = %d, want 2", len(merged))
	}
	if merged["keep"].DashboardUsername != "admin" || merged["keep"].DashboardPassword != "secret" {
		t.Errorf("saved credentials were not preserved: %+v", merged["keep"])
	}
	if merged["keep"].Name != "Rev keep" {
		t.Errorf("name = %q, want recovered name", merged["keep"].Name)
	}
	if _, exists := merged["gone"]; exists {
		t.Error("removed instance survived the rebuild")
	}
}
