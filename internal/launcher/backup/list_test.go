package backup

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestParseMetadataDefaultsIncludesDataToTrue(t *testing.T) {
	meta, err := parseMetadata("created_at = \"2026-01-01T00:00:00Z\"\ninstance_name = \"main\"\ninstance_id = \"abc\"\nversion = \"v4.29.4\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if !meta.IncludesData {
		t.Error("includes_data defaulted to false")
	}
	meta, err = parseMetadata("created_at = \"x\"\ninstance_name = \"main\"\ninstance_id = \"abc\"\nversion = \"v4.29.4\"\nincludes_data = false\n")
	if err != nil {
		t.Fatal(err)
	}
	if meta.IncludesData {
		t.Error("explicit includes_data = false was overwritten")
	}
}

func TestReadZipMetadataRoundTrips(t *testing.T) {
	dir := t.TempDir()
	archivePath := filepath.Join(dir, "backup.zip")
	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	entry, err := writer.Create("backup.toml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("created_at = \"2026-01-01T00:00:00Z\"\ninstance_name = \"main\"\ninstance_id = \"abc\"\nversion = \"v4.29.4\"\n")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	meta, err := readBackupMetadata(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	if meta.InstanceName != "main" || meta.InstanceID != "abc" || !meta.IncludesData {
		t.Errorf("metadata = %+v", meta)
	}
}
