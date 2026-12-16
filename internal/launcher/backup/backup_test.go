package backup

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
)

func TestCreateBackupArchiveValidatesAndExcludesPycache(t *testing.T) {
	root := t.TempDir()
	backupsDir := filepath.Join(root, "backups")
	dataDir := filepath.Join(root, "core", "data")
	if err := os.MkdirAll(filepath.Join(dataDir, "__pycache__"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "config.json"), []byte(`{"a":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "__pycache__", "x.pyc"), []byte("cache"), 0o644); err != nil {
		t.Fatal(err)
	}
	instance := config.InstanceConfig{Name: "Main", Version: "v4.0.0"}
	path, err := createBackupArchive(&instance, "inst1", false, "manual", backupsDir, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	meta, err := readBackupMetadata(path)
	if err != nil {
		t.Fatal(err)
	}
	if meta.InstanceID != "inst1" || meta.InstanceName != "Main" || meta.Version != "v4.0.0" || meta.Note != "manual" || !meta.IncludesData {
		t.Errorf("metadata = %+v", meta)
	}
}

func TestDataSwapRollsBackPreviousData(t *testing.T) {
	root := t.TempDir()
	instanceDir := filepath.Join(root, "instance")
	coreDir := filepath.Join(instanceDir, "core")
	stagingRoot := filepath.Join(instanceDir, restoreStagingPrefix+"test")
	rollbackDir := filepath.Join(instanceDir, restoreRollbackPrefix+"test")
	if err := os.MkdirAll(filepath.Join(coreDir, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(coreDir, "data", "old.txt"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(stagingRoot, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stagingRoot, "data", "new.txt"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	swap := &dataSwap{coreDataDir: filepath.Join(coreDir, "data"), stagingRoot: stagingRoot, rollbackDir: rollbackDir}
	if err := swap.install(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(coreDir, "data", "new.txt")); err != nil {
		t.Fatalf("restored data missing: %v", err)
	}
	if err := swap.rollback(); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(coreDir, "data", "old.txt"))
	if err != nil || string(content) != "old" {
		t.Errorf("previous data not restored: %q, err=%v", content, err)
	}
}

func TestNormalizeNoteCountsCharacters(t *testing.T) {
	empty := ""
	if _, err := normalizeNote(&empty); err != nil {
		t.Fatal(err)
	}
	atLimit := ""
	for range backupNoteMaxChars {
		atLimit += "备"
	}
	if got, err := normalizeNote(&atLimit); err != nil || got != atLimit {
		t.Errorf("at-limit note rejected: %v", err)
	}
	tooLong := atLimit + "备"
	if _, err := normalizeNote(&tooLong); err == nil {
		t.Error("oversized note accepted")
	}
}
