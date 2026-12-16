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
