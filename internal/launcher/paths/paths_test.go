package paths

import (
	"os"
	"path/filepath"
	"testing"
)

// redirectEnvironment points every environment lookup at a temporary root so
// each test controls the override, portable, and default candidates.
func redirectEnvironment(t *testing.T) (home string, configDir string, exeDir string) {
	t.Helper()
	root := t.TempDir()
	home = filepath.Join(root, "home")
	configDir = filepath.Join(root, "config")
	exeDir = filepath.Join(root, "app")
	for _, dir := range []string{home, configDir, exeDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	previousHome, previousConfig, previousExe := homeDirFn, configDirFn, executableFn
	homeDirFn = func() (string, error) { return home, nil }
	configDirFn = func() (string, error) { return configDir, nil }
	executableFn = func() (string, error) { return filepath.Join(exeDir, "astrbot-go.exe"), nil }
	resetForTest()

	t.Cleanup(func() {
		homeDirFn, configDirFn, executableFn = previousHome, previousConfig, previousExe
		resetForTest()
	})
	return home, configDir, exeDir
}

func writeOverride(t *testing.T, configDir, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(configDir, LauncherConfigSubdir), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(configDir, LauncherConfigSubdir, dataDirOverrideFile)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDataDirDefaultsToThePerUserLocation(t *testing.T) {
	home, _, _ := redirectEnvironment(t)

	dir, mode, err := resolveDataDir()
	if err != nil {
		t.Fatal(err)
	}
	if dir != filepath.Join(home, defaultDataDirName) {
		t.Errorf("dir = %q", dir)
	}
	if mode != ModeDefault {
		t.Errorf("mode = %q, want default", mode)
	}
}

func TestDataDirOverrideWinsOverThePortableMarker(t *testing.T) {
	_, configDir, exeDir := redirectEnvironment(t)

	// The portable marker opts in, but the override must still win.
	marker := filepath.Join(exeDir, portableMarkerFile)
	if err := os.WriteFile(marker, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	override := filepath.Join(exeDir, "custom-data")
	if err := os.MkdirAll(override, 0o755); err != nil {
		t.Fatal(err)
	}
	writeOverride(t, configDir, `{"data_dir": "`+filepath.ToSlash(override)+`"}`)

	dir, mode, err := resolveDataDir()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := filepath.Clean(dir), filepath.Clean(override); got != want {
		t.Errorf("dir = %q, want %q", got, want)
	}
	if mode != ModeOverride {
		t.Errorf("mode = %q, want override", mode)
	}
}

func TestPortableMarkerSelectsThePortableDirectory(t *testing.T) {
	_, _, exeDir := redirectEnvironment(t)
	if err := os.WriteFile(filepath.Join(exeDir, portableMarkerFile), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	dir, mode, err := resolveDataDir()
	if err != nil {
		t.Fatal(err)
	}
	if dir != filepath.Join(exeDir, portableDataDir) {
		t.Errorf("dir = %q", dir)
	}
	if mode != ModePortable {
		t.Errorf("mode = %q, want portable", mode)
	}
}

func TestExistingDataDirectoryOptsIntoPortableMode(t *testing.T) {
	_, _, exeDir := redirectEnvironment(t)
	if err := os.MkdirAll(filepath.Join(exeDir, portableDataDir), 0o755); err != nil {
		t.Fatal(err)
	}

	_, mode, err := resolveDataDir()
	if err != nil {
		t.Fatal(err)
	}
	if mode != ModePortable {
		t.Errorf("mode = %q, want portable", mode)
	}
}

func TestCorruptedOverrideIsIgnored(t *testing.T) {
	_, configDir, exeDir := redirectEnvironment(t)
	if err := os.WriteFile(filepath.Join(exeDir, portableMarkerFile), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	writeOverride(t, configDir, "not json")

	_, mode, err := resolveDataDir()
	if err != nil {
		t.Fatal(err)
	}
	// The portable marker is the next candidate after a broken override.
	if mode != ModePortable {
		t.Errorf("mode = %q, want portable", mode)
	}
}

func TestOverridePointingAtAFileIsIgnored(t *testing.T) {
	_, configDir, exeDir := redirectEnvironment(t)
	target := filepath.Join(exeDir, "not-a-dir.txt")
	if err := os.WriteFile(target, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	writeOverride(t, configDir, `{"data_dir": "`+filepath.ToSlash(target)+`"}`)

	_, mode, err := resolveDataDir()
	if err != nil {
		t.Fatal(err)
	}
	if mode != ModeDefault {
		t.Errorf("mode = %q, want default", mode)
	}
}

func TestRelativeOverrideIsIgnored(t *testing.T) {
	_, configDir, _ := redirectEnvironment(t)
	writeOverride(t, configDir, `{"data_dir": "relative/path"}`)

	_, mode, err := resolveDataDir()
	if err != nil {
		t.Fatal(err)
	}
	if mode != ModeDefault {
		t.Errorf("mode = %q, want default", mode)
	}
}

func TestConfigAndManifestPathsLiveInTheDataDirectory(t *testing.T) {
	home, _, _ := redirectEnvironment(t)

	configPath, err := ConfigJSONPath()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, defaultDataDirName, "config.json"); configPath != want {
		t.Errorf("configPath = %q, want %q", configPath, want)
	}

	manifestPath, err := ManifestJSONPath()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, defaultDataDirName, "manifest.json"); manifestPath != want {
		t.Errorf("manifestPath = %q, want %q", manifestPath, want)
	}
}

func TestEnsureDataDirsCreatesTheRecordSubdirectories(t *testing.T) {
	home, _, _ := redirectEnvironment(t)

	if err := EnsureDataDirs(); err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(home, defaultDataDirName)
	for _, name := range []string{"components", "versions", "instances", "backups"} {
		if !isDir(filepath.Join(base, name)) {
			t.Errorf("%s was not created", name)
		}
	}
}

func TestSetDataDirOverridePersistsAndResets(t *testing.T) {
	home, _, _ := redirectEnvironment(t)
	custom := filepath.Join(t.TempDir(), "custom")
	if err := os.MkdirAll(custom, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := SetDataDirOverride(custom); err != nil {
		t.Fatal(err)
	}
	dir, err := DataDir()
	if err != nil {
		t.Fatal(err)
	}
	if dir != custom {
		t.Errorf("dir = %q, want %q", dir, custom)
	}
	mode, err := DataDirMode()
	if err != nil {
		t.Fatal(err)
	}
	if mode != ModeOverride {
		t.Errorf("mode = %q, want override", mode)
	}

	if err := SetDataDirOverride(""); err != nil {
		t.Fatal(err)
	}
	dir, err = DataDir()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, defaultDataDirName); dir != want {
		t.Errorf("dir after reset = %q, want %q", dir, want)
	}
}

func TestSetDataDirOverrideRejectsRelativePath(t *testing.T) {
	redirectEnvironment(t)
	if err := SetDataDirOverride("relative/path"); err == nil {
		t.Fatal("relative override was accepted")
	}
}

func TestResolveWithinDirRejectsTraversalAndOutsideTargets(t *testing.T) {
	base := t.TempDir()
	inside := filepath.Join(base, "child")
	outside := t.TempDir()
	if err := os.MkdirAll(inside, 0o755); err != nil {
		t.Fatal(err)
	}

	if _, err := ResolveWithinDir(base, inside); err != nil {
		t.Fatalf("inside target rejected: %v", err)
	}
	if _, err := ResolveWithinDir(base, outside); err == nil {
		t.Fatal("outside target accepted")
	}
}
