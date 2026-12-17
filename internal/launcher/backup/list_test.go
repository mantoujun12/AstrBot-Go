package backup

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testBackupMetadata = "created_at = \"2026-01-01T00:00:00Z\"\ninstance_name = \"main\"\ninstance_id = \"abc\"\nversion = \"v4.29.4\"\n"

type backupTarEntry struct {
	header  tar.Header
	content []byte
}

func writeBackupTarGz(t *testing.T, path string, entries []backupTarEntry) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(file)
	tw := tar.NewWriter(gz)
	for _, entry := range entries {
		header := entry.header
		if entry.content != nil {
			header.Size = int64(len(entry.content))
		}
		if err := tw.WriteHeader(&header); err != nil {
			t.Fatal(err)
		}
		if len(entry.content) > 0 {
			if _, err := tw.Write(entry.content); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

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

func TestReadTarGzMetadataRejectsTruncatedTrailer(t *testing.T) {
	dir := t.TempDir()
	archivePath := filepath.Join(dir, "backup.tar.gz")
	writeBackupTarGz(t, archivePath, []backupTarEntry{
		{header: tar.Header{Name: "backup.toml", Mode: 0o644}, content: []byte(testBackupMetadata)},
	})
	info, err := os.Stat(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(archivePath, info.Size()-8); err != nil {
		t.Fatal(err)
	}
	if _, err := readTarGzMetadata(archivePath); err == nil {
		t.Fatal("tar.gz backup with a truncated gzip trailer was accepted")
	}
}

func TestReadTarGzMetadataRejectsOversizedSkippedHeader(t *testing.T) {
	dir := t.TempDir()
	archivePath := filepath.Join(dir, "backup.tar.gz")
	writeBackupTarGz(t, archivePath, []backupTarEntry{
		{header: tar.Header{Name: "skipped", Typeflag: tar.TypeSymlink, Linkname: "target", Mode: 0o777, Size: 5 << 30}},
		{header: tar.Header{Name: "backup.toml", Mode: 0o644}, content: []byte(testBackupMetadata)},
	})
	if _, err := readTarGzMetadata(archivePath); err == nil {
		t.Fatal("backup metadata read accepted an oversized skipped tar header")
	}
}

func TestReadTarGzMetadataRejectsOversizedEntryMetadata(t *testing.T) {
	dir := t.TempDir()
	archivePath := filepath.Join(dir, "backup.tar.gz")
	writeBackupTarGz(t, archivePath, []backupTarEntry{
		{
			header: tar.Header{
				Name:       "other",
				Typeflag:   tar.TypeSymlink,
				Linkname:   "target",
				Mode:       0o777,
				PAXRecords: map[string]string{"comment": strings.Repeat("a", 300<<10)},
			},
		},
		{header: tar.Header{Name: "backup.toml", Mode: 0o644}, content: []byte(testBackupMetadata)},
	})
	if _, err := readTarGzMetadata(archivePath); err == nil {
		t.Fatal("backup metadata read accepted oversized tar entry metadata")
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
