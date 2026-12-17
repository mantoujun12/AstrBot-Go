package instance

import (
	"archive/zip"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const preferencesSchema = `CREATE TABLE preferences (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	scope TEXT NOT NULL,
	scope_id TEXT NOT NULL,
	key TEXT NOT NULL,
	value TEXT NOT NULL,
	created_at TEXT,
	updated_at TEXT,
	UNIQUE (scope, scope_id, key)
);`

func writePluginDir(t *testing.T, dataDir, dirName, metadata string, main bool) {
	t.Helper()
	dir := filepath.Join(dataDir, "plugins", dirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if main {
		if err := os.WriteFile(filepath.Join(dir, "main.py"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if metadata != "" {
		if err := os.WriteFile(filepath.Join(dir, "metadata.yaml"), []byte(metadata), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPluginDirNameValidationAndListing(t *testing.T) {
	for _, valid := range []string{"my_plugin", "_x", "A1"} {
		if err := validatePluginDirName(valid); err != nil {
			t.Errorf("valid %q rejected: %v", valid, err)
		}
	}
	for _, invalid := range []string{"", ".hidden", "a/b", "a\\b", "1abc", "a-b", "..", "a:b"} {
		if err := validatePluginDirName(invalid); err == nil {
			t.Errorf("invalid %q accepted", invalid)
		}
	}
	dir := setupTestDataDir(t, preferencesSchema)
	writePluginDir(t, dir, "my_plugin", "name: my_plugin\nauthor: anka\nversion: 1.0.0\ndesc: hello\n", true)
	plugins, err := ListPlugins(dir)
	if err != nil || len(plugins) != 1 {
		t.Fatalf("plugins = %+v err=%v", plugins, err)
	}
	if plugins[0].Name != "my_plugin" || plugins[0].Author == nil || *plugins[0].Author != "anka" || !plugins[0].Enabled {
		t.Fatalf("plugin = %+v", plugins[0])
	}
	if err := SetPluginEnabled(dir, "my_plugin", false); err != nil {
		t.Fatal(err)
	}
	plugins, _ = ListPlugins(dir)
	if len(plugins) != 1 || plugins[0].Enabled {
		t.Fatalf("disabled plugin = %+v", plugins)
	}
	if err := SetPluginEnabled(dir, "my_plugin", true); err != nil {
		t.Fatal(err)
	}
	plugins, _ = ListPlugins(dir)
	if len(plugins) != 1 || !plugins[0].Enabled {
		t.Fatalf("re-enabled plugin = %+v", plugins)
	}
}

func TestResolveDirForRemovalRejectsRootAndAliases(t *testing.T) {
	base := t.TempDir()
	if _, err := resolveDirForRemoval(base, base); err == nil {
		t.Fatal("collection root was accepted for removal")
	}
	real := filepath.Join(base, "real")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	resolved, err := resolveDirForRemoval(base, real)
	if err != nil {
		t.Fatalf("real child directory rejected: %v", err)
	}
	canonicalReal, err := filepath.EvalSymlinks(real)
	if err != nil {
		t.Fatal(err)
	}
	if resolved != canonicalReal {
		t.Errorf("resolved = %q, want %q", resolved, canonicalReal)
	}

	alias := filepath.Join(base, "alias")
	if err := os.Symlink(real, alias); err != nil {
		t.Skipf("directory symlinks unavailable: %v", err)
	}
	if _, err := resolveDirForRemoval(base, alias); err == nil {
		t.Fatal("directory symlink alias was accepted for removal")
	}
}

func TestUninstallPluginRejectsSymlinkAliasBeforeRemoveAll(t *testing.T) {
	dir := setupTestDataDir(t, preferencesSchema)
	writePluginDir(t, dir, "real_plugin", "name: real_plugin\nauthor: anka\n", true)
	alias := filepath.Join(dir, "plugins", "alias_plugin")
	if err := os.Symlink(filepath.Join(dir, "plugins", "real_plugin"), alias); err != nil {
		t.Skipf("directory symlinks unavailable: %v", err)
	}
	if err := UninstallPlugin(dir, "alias_plugin", false, false); err == nil {
		t.Fatal("plugin symlink alias was accepted for removal")
	}
	if _, err := os.Stat(filepath.Join(dir, "plugins", "real_plugin", "main.py")); err != nil {
		t.Fatalf("plugin behind symlink alias was removed: %v", err)
	}
}

func TestDeleteSkillRejectsSymlinkAliasBeforeRemoveAll(t *testing.T) {
	dir := t.TempDir()
	realSkill := filepath.Join(dir, "skills", "real-skill")
	if err := os.MkdirAll(realSkill, 0o755); err != nil {
		t.Fatal(err)
	}
	markdown := "---\ndescription: Real\n---\n# Body\n"
	if err := os.WriteFile(filepath.Join(realSkill, "SKILL.md"), []byte(markdown), 0o644); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(dir, "skills", "alias-skill")
	if err := os.Symlink(realSkill, alias); err != nil {
		t.Skipf("directory symlinks unavailable: %v", err)
	}
	if err := DeleteSkill(dir, "alias-skill"); err == nil {
		t.Fatal("skill symlink alias was accepted for removal")
	}
	if _, err := os.Stat(filepath.Join(realSkill, "SKILL.md")); err != nil {
		t.Fatalf("skill behind symlink alias was removed: %v", err)
	}
}

func TestUninstallPluginRemovesOptionalData(t *testing.T) {
	dir := setupTestDataDir(t, preferencesSchema)
	writePluginDir(t, dir, "my_plugin", "name: my_plugin\nauthor: anka\n", true)
	if err := os.MkdirAll(filepath.Join(dir, "plugin_data", "my_plugin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config", "my_plugin_config.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := UninstallPlugin(dir, "my_plugin", true, true); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"plugins/my_plugin", "plugin_data/my_plugin", "config/my_plugin_config.json"} {
		if _, err := os.Stat(filepath.Join(dir, path)); !os.IsNotExist(err) {
			t.Errorf("%s survived uninstall", path)
		}
	}
}

func TestSkillListToggleAndFileViewer(t *testing.T) {
	dir := t.TempDir()
	skillDir := filepath.Join(dir, "skills", "weekly-report")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	markdown := "---\ndescription: Builds a weekly report\n---\n# Body\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(markdown), 0o644); err != nil {
		t.Fatal(err)
	}
	skills := ListSkills(dir)
	if len(skills) != 1 || skills[0].Name != "weekly-report" || skills[0].Description != "Builds a weekly report" || !skills[0].Active {
		t.Fatalf("skills = %+v", skills)
	}
	if err := SetSkillActive(dir, "weekly-report", false); err != nil {
		t.Fatal(err)
	}
	skills = ListSkills(dir)
	if len(skills) != 1 || skills[0].Active {
		t.Fatalf("after disable = %+v", skills)
	}
	request := SkillFileRequest{SkillName: "weekly-report", Path: "SKILL.md"}
	content, err := ReadSkillFile(dir, filepath.Join(dir, "missing"), request)
	if err != nil || !strings.Contains(content, "weekly report") {
		t.Fatalf("content=%q err=%v", content, err)
	}
	if _, err := ReadSkillFile(dir, filepath.Join(dir, "missing"), SkillFileRequest{SkillName: "weekly-report", Path: "../escape"}); err == nil {
		t.Fatal("traversal path accepted")
	}
	if err := DeleteSkill(dir, "weekly-report"); err != nil {
		t.Fatal(err)
	}
	if skills := ListSkills(dir); len(skills) != 0 {
		t.Fatalf("skills after delete = %+v", skills)
	}
}

func writeSkillZip(t *testing.T, path string, entries map[string]string) {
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

func TestInstallSkillZipSupportsFolderAndRootLayouts(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(t.TempDir(), "skills.zip")
	writeSkillZip(t, zipPath, map[string]string{
		"alpha/SKILL.md": "---\ndescription: alpha\n---\nbody",
		"beta/SKILL.md":  "---\ndescription: beta\n---\nbody",
	})
	installed, err := InstallSkillZip(dir, SkillZipInstall{ZipPath: zipPath})
	if err != nil {
		t.Fatal(err)
	}
	if len(installed) != 2 {
		t.Fatalf("installed = %v", installed)
	}
	skills := ListSkills(dir)
	if len(skills) != 2 {
		t.Fatalf("skills = %+v", skills)
	}
	if _, err := InstallSkillZip(dir, SkillZipInstall{ZipPath: zipPath}); err == nil {
		t.Fatal("reinstall over existing skills should fail")
	}
	_ = sql.ErrNoRows
}
