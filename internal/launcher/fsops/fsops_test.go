package fsops

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCreatePrivateSiblingFileModeAndUniqueness(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "record.json")

	firstPath, first, err := CreatePrivateSiblingFile(dest, "part")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = first.Close() }()
	secondPath, second, err := CreatePrivateSiblingFile(dest, "part")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = second.Close() }()
	if firstPath == secondPath {
		t.Fatalf("temporary file paths collided: %q", firstPath)
	}
	if filepath.Dir(firstPath) != dir || filepath.Dir(secondPath) != dir {
		t.Errorf("temporary files are not siblings: %q, %q", firstPath, secondPath)
	}
	if runtime.GOOS == "windows" {
		return
	}

	firstInfo, err := first.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if mode := firstInfo.Mode().Perm(); mode != 0o600 {
		t.Errorf("new temporary file mode = %o, want 600", mode)
	}

	if err := os.WriteFile(dest, []byte("old"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dest, 0o400); err != nil {
		t.Fatal(err)
	}
	readOnlyPath, readOnly, err := CreatePrivateSiblingFile(dest, "part")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = readOnly.Close()
		_ = os.Remove(readOnlyPath)
	}()
	readOnlyInfo, err := readOnly.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if mode := readOnlyInfo.Mode().Perm(); mode != 0o400 {
		t.Errorf("existing owner bits were not preserved: mode = %o, want 400", mode)
	}

	if err := os.Chmod(dest, 0o666); err != nil {
		t.Fatal(err)
	}
	groupPath, group, err := CreatePrivateSiblingFile(dest, "part")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = group.Close()
		_ = os.Remove(groupPath)
	}()
	groupInfo, err := group.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if mode := groupInfo.Mode().Perm(); mode != 0o600 {
		t.Errorf("broad existing mode was not restricted: mode = %o, want 600", mode)
	}
}
