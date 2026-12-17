package instance

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClearPycacheRecursiveRemovesCachesAndKeepsSources(t *testing.T) {
	root := t.TempDir()
	cacheDir := filepath.Join(root, "pkg", "__pycache__")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cached := filepath.Join(cacheDir, "module.cpython-312.pyc")
	if err := os.WriteFile(cached, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	stray := filepath.Join(root, "stray.pyc")
	if err := os.WriteFile(stray, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(root, "pkg", "module.py")
	if err := os.WriteFile(source, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := clearPycacheRecursive(root); err != nil {
		t.Fatal(err)
	}

	for _, removed := range []string{cacheDir, stray} {
		if _, err := os.Stat(removed); !os.IsNotExist(err) {
			t.Errorf("%s still exists after cleanup", removed)
		}
	}
	if _, err := os.Stat(source); err != nil {
		t.Errorf("source file was removed: %v", err)
	}
}
