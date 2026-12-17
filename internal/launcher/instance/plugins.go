package instance

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/archive"
	launcherNet "github.com/mantoujun12/AstrBot-Go/internal/launcher/net"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

const (
	pluginMarketURL        = "https://cloud.astrbot.app/api/v1/market/plugins"
	pluginDownloadMaxBytes = 256 * 1024 * 1024
	pluginMetadataMaxBytes = 1024 * 1024
	pluginStagingPrefix    = ".plugin-install-"
	pluginBackupPrefix     = ".plugin-backup-"
	pluginDownloadTimeout  = 600 * time.Second
)

// PluginMarketCategory is one market category.
type PluginMarketCategory struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Icon string `json:"icon"`
}

// PluginMarketItem is one market listing.
type PluginMarketItem struct {
	PluginID       string   `json:"plugin_id"`
	Author         string   `json:"author"`
	Name           string   `json:"name"`
	DisplayName    *string  `json:"display_name"`
	Description    *string  `json:"description"`
	RepositoryURL  *string  `json:"repository_url"`
	DownloadURL    *string  `json:"download_url"`
	LogoURL        *string  `json:"logo_url"`
	Tags           []string `json:"tags"`
	Category       *string  `json:"category"`
	AstrBotVersion *string  `json:"astrbot_version"`
	Official       bool     `json:"official"`
	Pinned         bool     `json:"pinned"`
	Downloads      int64    `json:"downloads"`
	GitHubStars    int64    `json:"github_stars"`
	LatestVersion  *string  `json:"latest_version"`
	UpdatedAt      *string  `json:"updated_at"`
}

// PluginMarketPage is one market page.
type PluginMarketPage struct {
	Categories     []PluginMarketCategory `json:"categories"`
	CategoryCounts map[string]int64       `json:"category_counts"`
	Items          []PluginMarketItem     `json:"items"`
	Page           int64                  `json:"page"`
	PageSize       int64                  `json:"page_size"`
	Total          int64                  `json:"total"`
}

type marketEnvelope struct {
	Code int64            `json:"code"`
	Msg  string           `json:"msg"`
	Data PluginMarketPage `json:"data"`
}

// FetchPluginMarket fetches one page of the official plugin market.
func FetchPluginMarket(ctx context.Context, client *launcherNet.Client, page, pageSize int64, search, category, sortBy *string) (PluginMarketPage, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 1
	}
	if pageSize > 100 {
		pageSize = 100
	}
	parsed, err := url.Parse(pluginMarketURL)
	if err != nil {
		return PluginMarketPage{}, apperr.Network("Invalid plugin market URL: " + err.Error())
	}
	query := parsed.Query()
	query.Set("page", fmt.Sprintf("%d", page))
	query.Set("page_size", fmt.Sprintf("%d", pageSize))
	if search != nil && strings.TrimSpace(*search) != "" {
		query.Set("search", strings.TrimSpace(*search))
	}
	if category != nil && strings.TrimSpace(*category) != "" {
		query.Set("category", strings.TrimSpace(*category))
	}
	if sortBy != nil {
		value := strings.TrimSpace(*sortBy)
		if value == "downloads" || value == "stars" || value == "updated" {
			query.Set("sort", value)
		}
	}
	parsed.RawQuery = query.Encode()
	envelope, err := launcherNet.FetchJSON[marketEnvelope](ctx, client, parsed.String())
	if err != nil {
		return PluginMarketPage{}, err
	}
	if envelope.Code != 200 {
		return PluginMarketPage{}, apperr.Network(fmt.Sprintf("Plugin market returned code %d: %s", envelope.Code, strings.TrimSpace(envelope.Msg)))
	}
	pageResult := envelope.Data
	if pageResult.Categories == nil {
		pageResult.Categories = []PluginMarketCategory{}
	}
	if pageResult.Items == nil {
		pageResult.Items = []PluginMarketItem{}
	}
	for i := range pageResult.Items {
		if pageResult.Items[i].Tags == nil {
			pageResult.Items[i].Tags = []string{}
		}
	}
	if pageResult.CategoryCounts == nil {
		pageResult.CategoryCounts = map[string]int64{}
	}
	return pageResult, nil
}

// InstancePlugin describes one installed plugin directory.
type InstancePlugin struct {
	DirName        string  `json:"dir_name"`
	Name           string  `json:"name"`
	Author         *string `json:"author"`
	Version        *string `json:"version"`
	Desc           *string `json:"desc"`
	Repo           *string `json:"repo"`
	AstrBotVersion *string `json:"astrbot_version"`
	Enabled        bool    `json:"enabled"`
	HasMetadata    bool    `json:"has_metadata"`
}

// PluginInstallRequest is a market plugin archive download request.
type PluginInstallRequest struct {
	DownloadURL string `json:"download_url"`
}

type pluginMetadata struct {
	Name           string `yaml:"name"`
	Author         string `yaml:"author"`
	Version        string `yaml:"version"`
	Desc           string `yaml:"desc"`
	Description    string `yaml:"description"`
	Repo           string `yaml:"repo"`
	AstrBotVersion string `yaml:"astrbot_version"`
}

func pluginStringPtr(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func readPluginMetadata(pluginDir string) (*pluginMetadata, error) {
	for _, file := range []string{"metadata.yaml", "metadata.yml"} {
		path := filepath.Join(pluginDir, file)
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if info.Size() > pluginMetadataMaxBytes {
			return nil, apperr.Io(fmt.Sprintf("Invalid plugin metadata: metadata exceeds the %d-byte size limit", pluginMetadataMaxBytes))
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return nil, apperr.Io("Failed to read plugin metadata: " + err.Error())
		}
		var metadata pluginMetadata
		if err := yaml.Unmarshal(content, &metadata); err != nil {
			return nil, apperr.Io("Invalid plugin metadata: " + err.Error())
		}
		if metadata.Desc == "" {
			metadata.Desc = metadata.Description
		}
		return &metadata, nil
	}
	return nil, nil
}

func validatePluginDirName(name string) error {
	if name == "" || strings.HasPrefix(name, ".") || strings.ContainsAny(name, "/\\:\x00") {
		return apperr.Io("Invalid plugin directory name: " + name)
	}
	for index, char := range name {
		if index == 0 {
			if !((char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || char == '_') {
				return apperr.Io("Invalid plugin directory name: " + name)
			}
			continue
		}
		if !((char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '_') {
			return apperr.Io("Invalid plugin directory name: " + name)
		}
	}
	return nil
}

func pluginModulePath(pluginDir, dirName string) string {
	entry := dirName
	if info, err := os.Stat(filepath.Join(pluginDir, "main.py")); err == nil && info.Mode().IsRegular() {
		entry = "main"
	}
	return "data.plugins." + dirName + "." + entry
}

func readInactivated(dataDir string) []string {
	if info, err := os.Stat(filepath.Join(dataDir, dataDBFile)); err != nil || !info.Mode().IsRegular() {
		return []string{}
	}
	db, err := openDataDB(dataDir)
	if err != nil {
		return []string{}
	}
	defer func() { _ = db.Close() }()
	if err := ensureTableDB(db, "preferences"); err != nil {
		return []string{}
	}
	values, err := readInactivatedDB(db)
	if err != nil {
		return []string{}
	}
	return values
}

func readInactivatedDB(db *sql.DB) ([]string, error) {
	var raw string
	err := db.QueryRow("SELECT value FROM preferences WHERE scope = 'global' AND scope_id = 'global' AND key = 'inactivated_plugins'").Scan(&raw)
	if err == sql.ErrNoRows {
		return []string{}, nil
	}
	if err != nil {
		return nil, apperr.Io("Database operation failed: " + err.Error())
	}
	var parsed struct {
		Val []string `json:"val"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return []string{}, nil
	}
	if parsed.Val == nil {
		return []string{}, nil
	}
	return parsed.Val, nil
}

func writeInactivatedDB(db *sql.DB, paths []string) error {
	value, err := json.Marshal(map[string]any{"val": paths})
	if err != nil {
		return apperr.Io(err.Error())
	}
	now := time.Now().UTC().Format("2006-01-02 15:04:05.000000")
	_, err = db.Exec(`INSERT INTO preferences (scope, scope_id, key, value, created_at, updated_at)
		VALUES ('global', 'global', 'inactivated_plugins', ?, ?, ?)
		ON CONFLICT(scope, scope_id, key)
		DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, string(value), now, now)
	if err != nil {
		return apperr.Io("Database operation failed: " + err.Error())
	}
	return nil
}

// ListPlugins lists installed plugin directories.
func ListPlugins(dataDir string) ([]InstancePlugin, error) {
	pluginsDir := filepath.Join(dataDir, "plugins")
	entries, err := os.ReadDir(pluginsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []InstancePlugin{}, nil
		}
		return nil, apperr.Io("Failed to read plugins directory: " + err.Error())
	}
	inactivated := readInactivated(dataDir)
	disabled := make(map[string]bool, len(inactivated))
	for _, path := range inactivated {
		disabled[path] = true
	}
	plugins := make([]InstancePlugin, 0)
	for _, entry := range entries {
		dirName := entry.Name()
		if strings.HasPrefix(dirName, ".") || !entry.IsDir() {
			continue
		}
		dirPath := filepath.Join(pluginsDir, dirName)
		mainExists := fileExists(filepath.Join(dirPath, "main.py"))
		moduleExists := fileExists(filepath.Join(dirPath, dirName+".py"))
		if !mainExists && !moduleExists {
			continue
		}
		metadata, metaErr := readPluginMetadata(dirPath)
		if metaErr != nil {
			slog.Warn("Ignoring unreadable metadata for plugin " + dirName + ": " + metaErr.Error())
			metadata = nil
		}
		name := dirName
		var author, version, desc, repo, astrBotVersion *string
		hasMetadata := metadata != nil
		if metadata != nil {
			if strings.TrimSpace(metadata.Name) != "" {
				name = metadata.Name
			}
			author = pluginStringPtr(strings.TrimSpace(metadata.Author))
			version = pluginStringPtr(metadata.Version)
			desc = pluginStringPtr(metadata.Desc)
			repo = pluginStringPtr(metadata.Repo)
			astrBotVersion = pluginStringPtr(metadata.AstrBotVersion)
		}
		plugins = append(plugins, InstancePlugin{
			DirName:        dirName,
			Name:           name,
			Author:         author,
			Version:        version,
			Desc:           desc,
			Repo:           repo,
			AstrBotVersion: astrBotVersion,
			Enabled:        !disabled[pluginModulePath(dirPath, dirName)],
			HasMetadata:    hasMetadata,
		})
	}
	sort.SliceStable(plugins, func(i, j int) bool {
		return strings.ToLower(plugins[i].Name) < strings.ToLower(plugins[j].Name)
	})
	return plugins, nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func findPluginDir(dataDir, dirName string) (string, error) {
	if err := validatePluginDirName(dirName); err != nil {
		return "", err
	}
	dir := filepath.Join(dataDir, "plugins", dirName)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return "", apperr.Io("Plugin not found: " + dirName)
	}
	return dir, nil
}

// SetPluginEnabled toggles the module path in inactivated_plugins.
func SetPluginEnabled(dataDir, dirName string, enabled bool) error {
	dir, err := findPluginDir(dataDir, dirName)
	if err != nil {
		return err
	}
	modulePath := pluginModulePath(dir, dirName)
	db, err := openDataDB(dataDir)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	if err := ensureTableDB(db, "preferences"); err != nil {
		return err
	}
	inactivated, err := readInactivatedDB(db)
	if err != nil {
		return err
	}
	updated := make([]string, 0, len(inactivated)+1)
	if enabled {
		for _, path := range inactivated {
			if path != modulePath {
				updated = append(updated, path)
			}
		}
	} else {
		found := false
		for _, path := range inactivated {
			if path == modulePath {
				found = true
			}
			updated = append(updated, path)
		}
		if !found {
			updated = append(updated, modulePath)
		}
	}
	if len(updated) == 0 {
		_, err = db.Exec("DELETE FROM preferences WHERE scope = 'global' AND scope_id = 'global' AND key = 'inactivated_plugins'")
		if err != nil {
			return apperr.Io("Database operation failed: " + err.Error())
		}
		return nil
	}
	return writeInactivatedDB(db, updated)
}

func isRealDir(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0
}

func resolveDirForRemoval(baseDir, target string) (string, error) {
	base, err := filepath.Abs(baseDir)
	if err != nil {
		return "", apperr.Io(err.Error())
	}
	canonicalBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		return "", apperr.Io(err.Error())
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", apperr.Io(err.Error())
	}
	resolvedTarget, err := filepath.EvalSymlinks(absTarget)
	if err != nil {
		return "", apperr.Io(err.Error())
	}
	rel, err := filepath.Rel(canonicalBase, resolvedTarget)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", apperr.Io("Path escapes plugin directory")
	}
	if resolvedTarget == canonicalBase || !isRealDir(base) || !isRealDir(absTarget) {
		return "", apperr.Io("Refusing to remove a collection root or directory alias")
	}
	return resolvedTarget, nil
}

func forgetDisabledMarker(dataDir, dirName string) {
	if info, err := os.Stat(filepath.Join(dataDir, dataDBFile)); err != nil || !info.Mode().IsRegular() {
		return
	}
	db, err := openDataDB(dataDir)
	if err != nil {
		return
	}
	defer func() { _ = db.Close() }()
	if err := ensureTableDB(db, "preferences"); err != nil {
		return
	}
	inactivated, err := readInactivatedDB(db)
	if err != nil {
		return
	}
	mainPath := "data.plugins." + dirName + ".main"
	dirPath := "data.plugins." + dirName + "." + dirName
	filtered := make([]string, 0, len(inactivated))
	for _, path := range inactivated {
		if path != mainPath && path != dirPath {
			filtered = append(filtered, path)
		}
	}
	if len(filtered) != len(inactivated) {
		if len(filtered) == 0 {
			_, _ = db.Exec("DELETE FROM preferences WHERE scope = 'global' AND scope_id = 'global' AND key = 'inactivated_plugins'")
		} else {
			_ = writeInactivatedDB(db, filtered)
		}
	}
}

// UninstallPlugin removes a plugin and optionally its config and data.
func UninstallPlugin(dataDir, dirName string, deleteConfig, deleteData bool) error {
	dir, err := findPluginDir(dataDir, dirName)
	if err != nil {
		return err
	}
	resolved, err := resolveDirForRemoval(filepath.Join(dataDir, "plugins"), dir)
	if err != nil {
		return apperr.Io("Failed to delete plugin: " + err.Error())
	}
	metadata, _ := readPluginMetadata(resolved)
	dataName := dirName
	if metadata != nil && strings.TrimSpace(metadata.Name) != "" {
		candidate := strings.TrimSpace(metadata.Name)
		if validatePluginDirName(candidate) == nil {
			dataName = candidate
		}
	}
	if err := os.RemoveAll(resolved); err != nil {
		return apperr.Io("Failed to delete plugin: " + err.Error())
	}
	if deleteConfig {
		cfgPath := filepath.Join(dataDir, "config", dirName+"_config.json")
		if info, err := os.Stat(cfgPath); err == nil && info.Mode().IsRegular() {
			if err := os.Remove(cfgPath); err != nil {
				return apperr.Io("Failed to delete plugin config: " + err.Error())
			}
		}
	}
	if deleteData {
		root := filepath.Join(dataDir, "plugin_data")
		dataDirPath := filepath.Join(root, dataName)
		if info, err := os.Stat(dataDirPath); err == nil && info.IsDir() {
			resolvedData, err := resolveDirForRemoval(root, dataDirPath)
			if err != nil {
				return err
			}
			if err := os.RemoveAll(resolvedData); err != nil {
				return apperr.Io("Failed to delete plugin data: " + err.Error())
			}
		}
	}
	forgetDisabledMarker(dataDir, dirName)
	return nil
}

func locatePluginRoot(extracted string) (string, error) {
	if fileExists(filepath.Join(extracted, "metadata.yaml")) || fileExists(filepath.Join(extracted, "metadata.yml")) {
		return extracted, nil
	}
	entries, err := os.ReadDir(extracted)
	if err != nil {
		return "", apperr.Io("Failed to read archive directory: " + err.Error())
	}
	candidates := make([]string, 0)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		candidate := filepath.Join(extracted, entry.Name())
		if fileExists(filepath.Join(candidate, "metadata.yaml")) || fileExists(filepath.Join(candidate, "metadata.yml")) {
			candidates = append(candidates, candidate)
		}
	}
	switch len(candidates) {
	case 1:
		return candidates[0], nil
	case 0:
		return "", apperr.Io("Plugin metadata file is missing from archive")
	default:
		return "", apperr.Io("Plugin archive contains multiple plugin directories")
	}
}

func ensureReplaceablePlugin(target, newName string) error {
	if info, err := os.Stat(target); err != nil || !info.IsDir() {
		return nil
	}
	metadata, err := readPluginMetadata(target)
	if err != nil {
		return err
	}
	existing := ""
	if metadata != nil {
		existing = strings.TrimSpace(metadata.Name)
	}
	if existing == newName {
		return nil
	}
	return apperr.Io("A different plugin already occupies directory " + newName)
}

func downloadPluginArchive(ctx context.Context, client *launcherNet.Client, rawURL, dest string) error {
	slog.Info("Downloading plugin archive from " + redact.URLForLog(rawURL))
	resp, err := launcherNet.SendGet(ctx, client, rawURL, false)
	if err != nil {
		return apperr.Network("Failed to download plugin: " + redact.Text(err.Error()))
	}
	defer func() { _ = resp.Body.Close() }()
	if err := launcherNet.EnsureSuccessStatus(resp, func(detail string) error {
		return apperr.Network("Plugin download failed: " + detail)
	}); err != nil {
		return err
	}
	file, err := os.Create(dest)
	if err != nil {
		return apperr.Io("Failed to create plugin download file: " + err.Error())
	}
	defer func() { _ = file.Close() }()
	buffer := make([]byte, 32*1024)
	var downloaded uint64
	for {
		read, readErr := resp.Body.Read(buffer)
		if read > 0 {
			downloaded += uint64(read)
			if downloaded > pluginDownloadMaxBytes {
				return apperr.Network("Plugin archive exceeds the maximum allowed size")
			}
			if _, err := file.Write(buffer[:read]); err != nil {
				return apperr.Io("Failed to write plugin download: " + err.Error())
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return apperr.Network("Failed to download plugin: " + readErr.Error())
		}
	}
	if downloaded == 0 {
		return apperr.Network("Downloaded plugin archive is empty")
	}
	return nil
}

func finalizePluginInstall(dataDir, staging string) (InstancePlugin, error) {
	zipPath := filepath.Join(staging, "plugin.zip")
	if err := archive.ValidateZip(zipPath); err != nil {
		return InstancePlugin{}, err
	}
	extracted := filepath.Join(staging, "extracted")
	limits := archive.DefaultLimits()
	limits.EntryBytes = pluginDownloadMaxBytes
	limits.TotalBytes = 2 * pluginDownloadMaxBytes
	if err := archive.ExtractZipFlat(zipPath, extracted, archive.RejectSymlinks, limits); err != nil {
		return InstancePlugin{}, err
	}
	pluginRoot, err := locatePluginRoot(extracted)
	if err != nil {
		return InstancePlugin{}, err
	}
	metadata, err := readPluginMetadata(pluginRoot)
	if err != nil {
		return InstancePlugin{}, err
	}
	if metadata == nil {
		return InstancePlugin{}, apperr.Io("Plugin metadata file is missing")
	}
	name := strings.TrimSpace(metadata.Name)
	if name == "" {
		return InstancePlugin{}, apperr.Io("Plugin metadata does not declare a name")
	}
	if err := validatePluginDirName(name); err != nil {
		return InstancePlugin{}, err
	}
	parent := filepath.Join(dataDir, "plugins")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return InstancePlugin{}, apperr.Io("Failed to create plugins directory: " + err.Error())
	}
	target := filepath.Join(parent, name)
	if err := ensureReplaceablePlugin(target, name); err != nil {
		return InstancePlugin{}, err
	}
	backup := filepath.Join(parent, pluginBackupPrefix+newDataUUID())
	hadPrevious := false
	if info, err := os.Stat(target); err == nil && info.IsDir() {
		if err := os.Rename(target, backup); err != nil {
			return InstancePlugin{}, apperr.Io("Failed to back up existing plugin: " + err.Error())
		}
		hadPrevious = true
	}
	if err := os.Rename(pluginRoot, target); err != nil {
		if hadPrevious {
			_ = os.Rename(backup, target)
		}
		return InstancePlugin{}, apperr.Io("Failed to move plugin into place: " + err.Error())
	}
	if hadPrevious {
		_ = os.RemoveAll(backup)
	}
	inactivated := readInactivated(dataDir)
	disabled := false
	modulePath := pluginModulePath(target, name)
	for _, path := range inactivated {
		if path == modulePath {
			disabled = true
			break
		}
	}
	return InstancePlugin{
		DirName:        name,
		Name:           name,
		Author:         pluginStringPtr(strings.TrimSpace(metadata.Author)),
		Version:        pluginStringPtr(metadata.Version),
		Desc:           pluginStringPtr(metadata.Desc),
		Repo:           pluginStringPtr(metadata.Repo),
		AstrBotVersion: pluginStringPtr(metadata.AstrBotVersion),
		Enabled:        !disabled,
		HasMetadata:    true,
	}, nil
}

// InstallPlugin downloads and installs a plugin archive into data/plugins.
func InstallPlugin(ctx context.Context, client *launcherNet.Client, dataDir string, request PluginInstallRequest) (InstancePlugin, error) {
	rawURL := strings.TrimSpace(request.DownloadURL)
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme != "https" {
		return InstancePlugin{}, apperr.Network("Plugin download URL must be HTTPS")
	}
	stagingRoot := filepath.Join(dataDir, "plugins")
	if err := os.MkdirAll(stagingRoot, 0o755); err != nil {
		return InstancePlugin{}, apperr.Io("Failed to create staging directory: " + err.Error())
	}
	staging := filepath.Join(stagingRoot, pluginStagingPrefix+newDataUUID())
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return InstancePlugin{}, apperr.Io("Failed to create staging directory: " + err.Error())
	}
	defer func() { _ = os.RemoveAll(staging) }()
	downloadCtx, cancel := context.WithTimeout(ctx, pluginDownloadTimeout)
	defer cancel()
	if err := downloadPluginArchive(downloadCtx, client, rawURL, filepath.Join(staging, "plugin.zip")); err != nil {
		return InstancePlugin{}, err
	}
	return finalizePluginInstall(dataDir, staging)
}
