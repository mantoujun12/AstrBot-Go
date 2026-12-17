package instance

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/archive"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/fsops"
)

const (
	skillConfigFile     = "skills.json"
	skillStagingPrefix  = ".skill-install-"
	skillEntryMaxBytes  = 32 * 1024 * 1024
	skillTotalMaxBytes  = 128 * 1024 * 1024
	skillFrontmatterMax = 64 * 1024
	skillFileMaxBytes   = 2 * 1024 * 1024
)

// InstanceSkill is one local skill directory.
type InstanceSkill struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Active      bool   `json:"active"`
}

// InstancePluginSkill is a read-only plugin or builtin star skill.
type InstancePluginSkill struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	PluginName  string `json:"plugin_name"`
	Builtin     bool   `json:"builtin"`
}

// SkillFileRequest addresses a skill file through the viewer.
type SkillFileRequest struct {
	SkillName  string  `json:"skill_name"`
	PluginName *string `json:"plugin_name"`
	Builtin    bool    `json:"builtin"`
	Path       string  `json:"path"`
}

// SkillDirEntry is one directory entry under a skill root.
type SkillDirEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	IsDir bool   `json:"is_dir"`
	Size  uint64 `json:"size"`
}

// SkillZipInstall is a picked skill ZIP archive.
type SkillZipInstall struct {
	ZipPath  string  `json:"zip_path"`
	NameHint *string `json:"name_hint"`
}

func isWindowsReservedSkillName(name string) bool {
	base := name
	if index := strings.IndexByte(name, '.'); index >= 0 {
		base = name[:index]
	}
	reserved := []string{"CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9"}
	for _, item := range reserved {
		if strings.EqualFold(base, item) {
			return true
		}
	}
	return false
}

func skillNameIsValid(name string) bool {
	if name == "" || strings.HasPrefix(name, ".") {
		return false
	}
	runes := []rune(name)
	for index, char := range runes {
		allowed := unicode.IsLetter(char) || unicode.IsDigit(char) || char == '_'
		if index == 0 {
			if !allowed {
				return false
			}
			continue
		}
		if !allowed && char != '.' && char != '-' {
			return false
		}
	}
	if strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") || isWindowsReservedSkillName(name) {
		return false
	}
	return true
}

func normalizeSkillName(name string) string {
	trimmed := strings.TrimSpace(name)
	trimmed = strings.ReplaceAll(trimmed, " ", "_")
	trimmed = strings.ReplaceAll(trimmed, "\t", "_")
	return trimmed
}

func validateSkillName(name string) error {
	if !skillNameIsValid(name) {
		return apperr.Io("Invalid skill name: " + name)
	}
	return nil
}

func skillsRoot(dataDir string) string { return filepath.Join(dataDir, "skills") }

func skillsConfigPath(dataDir string) string { return filepath.Join(dataDir, skillConfigFile) }

func skillMarkdown(skillDir string) string {
	canonical := filepath.Join(skillDir, "SKILL.md")
	if fileExists(canonical) {
		return canonical
	}
	legacy := filepath.Join(skillDir, "skill.md")
	if fileExists(legacy) {
		return legacy
	}
	return ""
}

type skillConfig struct {
	Skills map[string]bool
}

func loadSkillConfig(dataDir string) skillConfig {
	result := skillConfig{Skills: map[string]bool{}}
	content, err := os.ReadFile(skillsConfigPath(dataDir))
	if err != nil {
		return result
	}
	var parsed struct {
		Skills map[string]struct {
			Active *bool `json:"active"`
		} `json:"skills"`
	}
	if err := json.Unmarshal(content, &parsed); err != nil {
		return result
	}
	for name, entry := range parsed.Skills {
		if entry.Active != nil {
			result.Skills[name] = *entry.Active
		}
	}
	return result
}

func saveSkillConfig(dataDir string, config skillConfig) error {
	skills := make(map[string]map[string]bool, len(config.Skills))
	for name, active := range config.Skills {
		skills[name] = map[string]bool{"active": active}
	}
	content, err := json.MarshalIndent(map[string]any{"skills": skills}, "", "  ")
	if err != nil {
		return apperr.Io("Failed to serialize skills config: " + err.Error())
	}
	return replaceSkillFile(skillsConfigPath(dataDir), content, "Failed to write skills config: ")
}

func replaceSkillFile(dest string, content []byte, errorPrefix string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return apperr.Io(errorPrefix + err.Error())
	}
	temp, file, err := fsops.CreateUniqueSiblingFile(dest, "skill")
	if err != nil {
		return apperr.Io(errorPrefix + err.Error())
	}
	if _, err := file.Write(content); err != nil {
		_ = file.Close()
		_ = os.Remove(temp)
		return apperr.Io(errorPrefix + err.Error())
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(temp)
		return apperr.Io(errorPrefix + err.Error())
	}
	if err := fsops.ReplaceFileAtomically(temp, dest); err != nil {
		_ = os.Remove(temp)
		return apperr.Io(errorPrefix + err.Error())
	}
	return nil
}

func parseFrontmatterDescription(markdownPath string) string {
	file, err := os.Open(markdownPath)
	if err != nil {
		return ""
	}
	defer func() { _ = file.Close() }()
	content := make([]byte, skillFrontmatterMax+1)
	read, _ := file.Read(content)
	if read > skillFrontmatterMax {
		content = content[:skillFrontmatterMax]
	} else {
		content = content[:read]
	}
	text := string(content)
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimSpace(strings.TrimSuffix(lines[0], "\r")) != "---" {
		return ""
	}
	var headerLines []string
	closed := false
	for _, line := range lines[1:] {
		if strings.TrimSpace(strings.TrimSuffix(line, "\r")) == "---" {
			closed = true
			break
		}
		headerLines = append(headerLines, line)
	}
	if !closed {
		return ""
	}
	var parsed struct {
		Description string `yaml:"description"`
	}
	if err := yaml.Unmarshal([]byte(strings.Join(headerLines, "\n")), &parsed); err != nil {
		return ""
	}
	return strings.TrimSpace(parsed.Description)
}

func descriptionOf(markdownPath string) string {
	if markdownPath == "" {
		return ""
	}
	return parseFrontmatterDescription(markdownPath)
}

// ListSkills lists local skills of an instance.
func ListSkills(dataDir string) []InstanceSkill {
	root := skillsRoot(dataDir)
	entries, err := os.ReadDir(root)
	if err != nil {
		return []InstanceSkill{}
	}
	config := loadSkillConfig(dataDir)
	skills := make([]InstanceSkill, 0)
	for _, entry := range entries {
		name := entry.Name()
		path := filepath.Join(root, name)
		if !skillNameIsValid(name) || !entry.IsDir() {
			continue
		}
		markdown := skillMarkdown(path)
		if markdown == "" {
			continue
		}
		active, ok := config.Skills[name]
		if !ok {
			active = true
		}
		skills = append(skills, InstanceSkill{Name: name, Description: descriptionOf(markdown), Active: active})
	}
	sort.SliceStable(skills, func(i, j int) bool { return skills[i].Name < skills[j].Name })
	return skills
}

func findSkillDir(dataDir, name string) (string, error) {
	if err := validateSkillName(name); err != nil {
		return "", err
	}
	dir := filepath.Join(skillsRoot(dataDir), name)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return "", apperr.Io("Skill not found: " + name)
	}
	return dir, nil
}

func skillRootDir(dataDir, builtinRoot string, request SkillFileRequest) (string, error) {
	if err := validateSkillName(request.SkillName); err != nil {
		return "", err
	}
	if request.PluginName == nil {
		root := filepath.Join(skillsRoot(dataDir), request.SkillName)
		if info, err := os.Stat(root); err != nil || !info.IsDir() {
			return "", apperr.Io("Skill not found: " + request.SkillName)
		}
		return root, nil
	}
	plugin := *request.PluginName
	if err := validatePluginDirName(plugin); err != nil {
		return "", err
	}
	pluginsRoot := filepath.Join(dataDir, "plugins")
	if request.Builtin {
		pluginsRoot = builtinRoot
	}
	skillsDir := filepath.Join(pluginsRoot, plugin, "skills")
	root := filepath.Join(skillsDir, request.SkillName)
	if request.SkillName == plugin {
		root = skillsDir
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return "", apperr.Io("Skill not found: " + request.SkillName)
	}
	return root, nil
}

func resolveSkillTarget(root, raw string) (string, error) {
	normalized := strings.ReplaceAll(raw, "\\", "/")
	if strings.TrimSpace(normalized) == "" {
		return root, nil
	}
	relative, ok := archive.ParseEntryRelPath(normalized)
	if !ok {
		return "", apperr.Io("Invalid skill path: " + raw)
	}
	base, err := filepath.Abs(root)
	if err != nil {
		return "", apperr.Io(err.Error())
	}
	if resolvedBase, err := filepath.EvalSymlinks(base); err == nil {
		base = resolvedBase
	}
	joined := filepath.Join(base, filepath.FromSlash(relative))
	rel, err := filepath.Rel(base, joined)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", apperr.Io("Invalid skill path: " + raw)
	}
	if resolved, err := filepath.EvalSymlinks(joined); err == nil {
		rel, err := filepath.Rel(base, resolved)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			return "", apperr.Io("Invalid skill path: " + raw)
		}
		return resolved, nil
	}
	return joined, nil
}

// ListSkillFiles lists one directory level of a skill.
func ListSkillFiles(dataDir, builtinRoot string, request SkillFileRequest) ([]SkillDirEntry, error) {
	root, err := skillRootDir(dataDir, builtinRoot, request)
	if err != nil {
		return nil, err
	}
	dir, err := resolveSkillTarget(root, request.Path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return nil, apperr.Io("Skill directory does not exist")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, apperr.Io("Failed to read skill directory: " + err.Error())
	}
	trimmed := strings.TrimSpace(request.Path)
	prefix := strings.ReplaceAll(trimmed, "\\", "/")
	result := make([]SkillDirEntry, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		path := name
		if prefix != "" {
			path = prefix + "/" + name
		}
		size := uint64(0)
		if !entry.IsDir() {
			if meta, err := entry.Info(); err == nil {
				size = uint64(meta.Size())
			}
		}
		result = append(result, SkillDirEntry{Name: name, Path: path, IsDir: entry.IsDir(), Size: size})
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].IsDir != result[j].IsDir {
			return result[i].IsDir
		}
		return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
	})
	return result, nil
}

// ReadSkillFile reads one UTF-8 text file from a skill.
func ReadSkillFile(dataDir, builtinRoot string, request SkillFileRequest) (string, error) {
	root, err := skillRootDir(dataDir, builtinRoot, request)
	if err != nil {
		return "", err
	}
	file, err := resolveSkillTarget(root, request.Path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() {
		return "", apperr.Io("Skill file does not exist")
	}
	if info.Size() > skillFileMaxBytes {
		return "", apperr.Io("Skill file is too large to preview")
	}
	content, err := os.ReadFile(file)
	if err != nil {
		return "", apperr.Io("Failed to read skill file: " + err.Error())
	}
	if !utf8.Valid(content) {
		return "", apperr.Io("Skill file is not valid UTF-8")
	}
	return string(content), nil
}

// WriteSkillFile writes one existing text file of a local skill.
func WriteSkillFile(dataDir, builtinRoot string, request SkillFileRequest, content string) error {
	if request.PluginName != nil || request.Builtin {
		return apperr.Io("Plugin and builtin skills are read-only")
	}
	root, err := skillRootDir(dataDir, builtinRoot, request)
	if err != nil {
		return err
	}
	file, err := resolveSkillTarget(root, request.Path)
	if err != nil {
		return err
	}
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() {
		return apperr.Io("Skill file does not exist")
	}
	return replaceSkillFile(file, []byte(content), "Failed to write skill file: ")
}

// SetSkillActive persists the enabled state of a local skill.
func SetSkillActive(dataDir, name string, active bool) error {
	if _, err := findSkillDir(dataDir, name); err != nil {
		return err
	}
	config := loadSkillConfig(dataDir)
	config.Skills[name] = active
	return saveSkillConfig(dataDir, config)
}

// DeleteSkill removes a local skill directory and its config entry.
func DeleteSkill(dataDir, name string) error {
	dir, err := findSkillDir(dataDir, name)
	if err != nil {
		return err
	}
	resolved, err := resolveDirForRemoval(skillsRoot(dataDir), dir)
	if err != nil {
		return apperr.Io("Failed to delete skill: " + err.Error())
	}
	if err := os.RemoveAll(resolved); err != nil {
		return apperr.Io("Failed to delete skill: " + err.Error())
	}
	config := loadSkillConfig(dataDir)
	if _, existed := config.Skills[name]; existed {
		delete(config.Skills, name)
		return saveSkillConfig(dataDir, config)
	}
	return nil
}

func validateImportedZipPath(zipPath string) error {
	if strings.HasPrefix(zipPath, `\\`) {
		return apperr.Io("Skill ZIP path is invalid")
	}
	info, err := os.Stat(zipPath)
	if err != nil || !info.Mode().IsRegular() {
		return apperr.Io("Skill ZIP path is invalid")
	}
	return nil
}

func installSkillDir(dataDir, source, name string) error {
	dest := filepath.Join(skillsRoot(dataDir), name)
	if _, err := os.Stat(dest); err == nil {
		return apperr.Io("Skill already exists: " + name)
	}
	if err := os.MkdirAll(skillsRoot(dataDir), 0o755); err != nil {
		return apperr.Io("Failed to install skill: " + err.Error())
	}
	if err := os.Rename(source, dest); err != nil {
		return apperr.Io("Failed to install skill: " + err.Error())
	}
	return nil
}

// InstallSkillZip installs skills from a local ZIP archive.
func InstallSkillZip(dataDir string, request SkillZipInstall) ([]string, error) {
	zipPath := strings.TrimSpace(request.ZipPath)
	if err := validateImportedZipPath(zipPath); err != nil {
		return nil, err
	}
	if err := archive.ValidateZip(zipPath); err != nil {
		return nil, err
	}
	root := skillsRoot(dataDir)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, apperr.Io("Failed to create staging directory: " + err.Error())
	}
	staging := filepath.Join(root, skillStagingPrefix+newDataUUID())
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return nil, apperr.Io("Failed to create staging directory: " + err.Error())
	}
	defer func() { _ = os.RemoveAll(staging) }()
	extracted := filepath.Join(staging, "extracted")
	limits := archive.DefaultLimits()
	limits.EntryBytes = skillEntryMaxBytes
	limits.TotalBytes = skillTotalMaxBytes
	mapper := func(rel string) (string, bool) {
		if rel == "__MACOSX" || strings.HasPrefix(rel, "__MACOSX/") {
			return "", false
		}
		return rel, true
	}
	if err := archive.ExtractZipMapped(zipPath, extracted, archive.RejectSymlinks, limits, mapper); err != nil {
		return nil, err
	}
	installed := make([]string, 0)
	if skillMarkdown(extracted) != "" {
		hint := "skill"
		if request.NameHint != nil && strings.TrimSpace(*request.NameHint) != "" {
			hint = strings.TrimSpace(*request.NameHint)
		}
		name := normalizeSkillName(hint)
		if err := validateSkillName(name); err != nil {
			return nil, err
		}
		if err := installSkillDir(dataDir, extracted, name); err != nil {
			return nil, err
		}
		installed = append(installed, name)
	} else {
		entries, err := os.ReadDir(extracted)
		if err != nil {
			return nil, apperr.Io("Failed to read archive directory: " + err.Error())
		}
		for _, entry := range entries {
			dir := filepath.Join(extracted, entry.Name())
			if !entry.IsDir() || skillMarkdown(dir) == "" {
				continue
			}
			name := normalizeSkillName(entry.Name())
			if !skillNameIsValid(name) {
				continue
			}
			if err := installSkillDir(dataDir, dir, name); err != nil {
				return nil, err
			}
			installed = append(installed, name)
		}
	}
	if len(installed) == 0 {
		return nil, apperr.Io("The archive does not contain a valid skill")
	}
	config := loadSkillConfig(dataDir)
	for _, name := range installed {
		config.Skills[name] = true
	}
	if err := saveSkillConfig(dataDir, config); err != nil {
		return nil, err
	}
	return installed, nil
}

func pluginSkillsUnder(pluginsRoot string, builtin bool) []InstancePluginSkill {
	entries, err := os.ReadDir(pluginsRoot)
	if err != nil {
		return []InstancePluginSkill{}
	}
	skills := make([]InstancePluginSkill, 0)
	for _, entry := range entries {
		pluginName := entry.Name()
		pluginDir := filepath.Join(pluginsRoot, pluginName)
		if !entry.IsDir() || strings.HasPrefix(pluginName, ".") || !skillNameIsValid(pluginName) {
			continue
		}
		skillsDir := filepath.Join(pluginDir, "skills")
		if info, err := os.Stat(skillsDir); err != nil || !info.IsDir() {
			continue
		}
		if markdown := skillMarkdown(skillsDir); markdown != "" {
			skills = append(skills, InstancePluginSkill{Name: pluginName, Description: descriptionOf(markdown), PluginName: pluginName, Builtin: builtin})
		}
		children, err := os.ReadDir(skillsDir)
		if err != nil {
			continue
		}
		for _, child := range children {
			name := child.Name()
			dir := filepath.Join(skillsDir, name)
			if !child.IsDir() || !skillNameIsValid(name) {
				continue
			}
			markdown := skillMarkdown(dir)
			if markdown == "" {
				continue
			}
			skills = append(skills, InstancePluginSkill{Name: name, Description: descriptionOf(markdown), PluginName: pluginName, Builtin: builtin})
		}
	}
	return skills
}

// ListPluginSkills lists plugin-provided and builtin-star skills.
func ListPluginSkills(dataDir, builtinRoot string) []InstancePluginSkill {
	skills := pluginSkillsUnder(filepath.Join(dataDir, "plugins"), false)
	skills = append(skills, pluginSkillsUnder(builtinRoot, true)...)
	sort.SliceStable(skills, func(i, j int) bool {
		if skills[i].PluginName != skills[j].PluginName {
			return skills[i].PluginName < skills[j].PluginName
		}
		return skills[i].Name < skills[j].Name
	})
	return skills
}
