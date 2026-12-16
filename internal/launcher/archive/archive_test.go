package archive

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func writeTestZip(t *testing.T, path string, entries map[string]string) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	for name, content := range entries {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func writeTestTarGz(t *testing.T, path string, entries map[string]string) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(file)
	tw := tar.NewWriter(gz)
	for name, content := range entries {
		header := &tar.Header{Name: name, Mode: 0o644, Size: int64(len(content))}
		if err := tw.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatal(err)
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

func TestParseEntryRelPathRejectsUnsafePaths(t *testing.T) {
	for _, raw := range []string{"", "../escape", "data/../../escape", "/absolute", "C:/Windows/file", "data\\..\\escape", "data/\x00bad", "./"} {
		if _, ok := ParseEntryRelPath(raw); ok {
			t.Errorf("ParseEntryRelPath(%q) accepted an unsafe path", raw)
		}
	}
	if got, ok := ParseEntryRelPath("./data//config.json"); !ok || got != "data/config.json" {
		t.Errorf("ParseEntryRelPath normalized = %q, ok = %v", got, ok)
	}
}

func TestExtractZipFlatStripsTopDirAndRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	zipPath := filepath.Join(root, "component.zip")
	writeTestZip(t, zipPath, map[string]string{
		"runtime/bin/tool.txt": "hello",
		"runtime/readme.md":    "readme",
	})
	dest := filepath.Join(root, "dest")
	if err := ExtractZipFlat(zipPath, dest, AllowContainedSymlinks, DefaultLimits()); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(dest, "bin", "tool.txt"))
	if err != nil || string(content) != "hello" {
		t.Fatalf("extracted content = %q, err = %v", content, err)
	}

	evilPath := filepath.Join(root, "evil.zip")
	writeTestZip(t, evilPath, map[string]string{
		"ok.txt":        "ok",
		"../escape.txt": "bad",
	})
	evilDest := filepath.Join(root, "evil-dest")
	if err := ExtractZipFlat(evilPath, evilDest, AllowContainedSymlinks, DefaultLimits()); err == nil {
		t.Fatal("zip traversal entry was accepted")
	}
	if _, err := os.Stat(filepath.Join(root, "escape.txt")); !os.IsNotExist(err) {
		t.Error("zip traversal wrote outside destination")
	}
}

func TestExtractTarGzFlatStripsTopDirAndRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	archivePath := filepath.Join(root, "component.tar.gz")
	writeTestTarGz(t, archivePath, map[string]string{
		"runtime/bin/tool.txt": "hello",
	})
	dest := filepath.Join(root, "dest")
	if err := ExtractTarGzFlat(archivePath, dest, AllowContainedSymlinks, DefaultLimits()); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(dest, "bin", "tool.txt"))
	if err != nil || string(content) != "hello" {
		t.Fatalf("extracted content = %q, err = %v", content, err)
	}
}

func TestValidateTarGzRejectsTruncatedArchive(t *testing.T) {
	root := t.TempDir()
	archivePath := filepath.Join(root, "truncated.tar.gz")
	writeTestTarGz(t, archivePath, map[string]string{"a.txt": "hello"})
	info, err := os.Stat(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(archivePath, info.Size()-8); err != nil {
		t.Fatal(err)
	}
	if err := ValidateTarGz(archivePath); err == nil {
		t.Fatal("truncated tar.gz was accepted")
	}
}

func TestValidateZipRejectsTruncatedArchive(t *testing.T) {
	root := t.TempDir()
	zipPath := filepath.Join(root, "truncated.zip")
	writeTestZip(t, zipPath, map[string]string{"a.txt": "hello"})
	info, err := os.Stat(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(zipPath, info.Size()-8); err != nil {
		t.Fatal(err)
	}
	if err := ValidateZip(zipPath); err == nil {
		t.Fatal("truncated zip was accepted")
	}
}

func TestSafeJoinRejectsDotSegmentsAndPrefixCollisions(t *testing.T) {
	root := filepath.Join(t.TempDir(), "dest")
	if _, err := safeJoin(root, "data/file.txt"); err != nil {
		t.Fatalf("safe path rejected: %v", err)
	}
	for _, rel := range []string{"../escape.txt", "data/../escape.txt", "data/./file", "./data/file", "data//file"} {
		if _, err := safeJoin(root, rel); err == nil {
			t.Errorf("unsafe relative path accepted: %q", rel)
		}
	}
}

func TestExtractZipRejectsAbsoluteMixedAndSymlinkEscapes(t *testing.T) {
	root := t.TempDir()
	for name, entries := range map[string]map[string]string{
		"absolute":     {"/etc/passwd": "bad"},
		"mixed":        {"data\\..\\escape.txt": "bad"},
		"mixed-prefix": {"..\\escape.txt": "bad"},
	} {
		zipPath := filepath.Join(root, name+".zip")
		writeTestZip(t, zipPath, entries)
		if err := ExtractZipFlat(zipPath, filepath.Join(root, "dest-"+name), RejectSymlinks, DefaultLimits()); err == nil {
			t.Errorf("zip with %s path was accepted", name)
		}
	}

	symlinkZip := filepath.Join(root, "symlink-escape.zip")
	file, err := os.Create(symlinkZip)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	header := &zip.FileHeader{Name: "dir/link"}
	header.SetMode(os.ModeSymlink | 0o777)
	entry, err := writer.CreateHeader(header)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("../../outside.txt")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(root, "dest-symlink")
	if err := ExtractZipFlat(symlinkZip, dest, AllowContainedSymlinks, DefaultLimits()); err == nil {
		t.Fatal("escaping symlink entry was accepted")
	}
	if _, err := os.Lstat(filepath.Join(dest, "dir", "link")); !os.IsNotExist(err) {
		t.Fatal("escaping symlink was created")
	}
}
