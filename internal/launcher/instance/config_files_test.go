package instance

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestConfigFileNameValidation(t *testing.T) {
	valid := []string{"cmd_config.json", "mcp_server.json", "config/a.json", "config/sub.yaml", "config/x.yml"}
	for _, name := range valid {
		if err := validateConfigFileName(name); err != nil {
			t.Errorf("valid name %q rejected: %v", name, err)
		}
	}
	invalid := []string{"../cmd_config.json", "config/../a.json", "config/a.txt", "config/sub/a.json", "data_v4.db", "config\\a.json"}
	for _, name := range invalid {
		if err := validateConfigFileName(name); err == nil {
			t.Errorf("invalid name %q accepted", name)
		}
	}
}

func TestWriteConfigFileUsesPrivateTempFilesAndPreservesOwnerBits(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission semantics")
	}
	dataDir := t.TempDir()
	name := "config/private.yaml"
	if err := WriteConfigFile(dataDir, name, "key: first\n"); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dataDir, filepath.FromSlash(name))
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("new config file mode = %o, want 600", mode)
	}

	if err := os.Chmod(dest, 0o400); err != nil {
		t.Fatal(err)
	}
	if err := WriteConfigFile(dataDir, name, "key: second\n"); err != nil {
		t.Fatal(err)
	}
	info, err = os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o400 {
		t.Errorf("existing owner bits were not preserved: mode = %o, want 400", mode)
	}
	content, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "second") {
		t.Errorf("config file was not updated: %q", content)
	}

	if err := os.Chmod(dest, 0o666); err != nil {
		t.Fatal(err)
	}
	if err := WriteConfigFile(dataDir, name, "key: third\n"); err != nil {
		t.Fatal(err)
	}
	info, err = os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("broad existing mode was not restricted: mode = %o, want 600", mode)
	}

	entries, err := os.ReadDir(filepath.Join(dataDir, "config"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "private.yaml" {
		t.Errorf("temporary config siblings remained: %v", entries)
	}
}
