package instance

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/archive"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/component"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/download"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/events"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/github"
	launcherNet "github.com/mantoujun12/AstrBot-Go/internal/launcher/net"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/network"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/tasks"
)

// RepairPreserveScope selects which instance data files survive a repair.
type RepairPreserveScope string

const (
	RepairDataDirectory          RepairPreserveScope = "data_directory"
	RepairConfigAndDataFiles     RepairPreserveScope = "config_and_data_files"
	RepairCoreConfigAndDataFiles RepairPreserveScope = "core_config_and_data_files"
	RepairDatabaseOnly           RepairPreserveScope = "database_only"
)

type progressMessage struct {
	Key      string
	Fallback string
}

var progressMessages = map[string]progressMessage{
	"ExtractingCode":         {"progress.deploy.extractingCode", "正在解压代码…"},
	"CodeExtracted":          {"progress.deploy.codeExtracted", "代码解压完成"},
	"CreatingVenv":           {"progress.deploy.creatingVenv", "正在创建虚拟环境…"},
	"VenvCreated":            {"progress.deploy.venvCreated", "虚拟环境创建完成"},
	"InstallingDeps":         {"progress.deploy.installingDeps", "正在安装依赖…"},
	"DepsInstalled":          {"progress.deploy.depsInstalled", "依赖安装完成"},
	"PreparingRepair":        {"progress.deploy.preparingRepair", "正在准备修复实例…"},
	"RestoringPreservedData": {"progress.deploy.restoringPreservedData", "正在恢复保留数据…"},
	"PreservedDataRestored":  {"progress.deploy.preservedDataRestored", "保留数据恢复完成"},
	"RepairDone":             {"progress.deploy.repairDone", "实例修复完成"},
	"DownloadingWebui":       {"progress.deploy.downloadingWebui", "正在下载 WebUI…"},
	"ExtractingWebui":        {"progress.deploy.extractingWebui", "正在解压 WebUI…"},
	"WebuiReplaced":          {"progress.deploy.webuiReplaced", "WebUI 替换完成"},
	"StartingInstance":       {"progress.deploy.startingInstance", "正在启动实例…"},
	"InstanceStarted":        {"progress.deploy.instanceStarted", "实例已启动"},
	"BackingUpData":          {"progress.deploy.backingUpData", "正在备份数据…"},
	"DataBackupDone":         {"progress.deploy.dataBackupDone", "数据备份完成"},
	"RestoringData":          {"progress.deploy.restoringData", "正在还原数据…"},
	"DataRestored":           {"progress.deploy.dataRestored", "数据还原完成"},
	"UpdateDone":             {"progress.deploy.updateDone", "更新完成"},
}

type deployProgressEvent struct {
	InstanceID string `json:"instance_id"`
	Step       string `json:"step"`
	Message    string `json:"message"`
	MessageKey string `json:"message_key"`
	Progress   uint8  `json:"progress"`
}

// EmitDeployProgress publishes a deploy progress event and updates any
// active deploy or repair task for the instance.
func EmitDeployProgress(instanceID, step, messageName string, progress uint8) error {
	message := progressMessages[messageName]
	events.Emit("deploy-progress", deployProgressEvent{
		InstanceID: instanceID,
		Step:       step,
		Message:    message.Fallback,
		MessageKey: message.Key,
		Progress:   progress,
	})
	return tasks.HandleInstanceProgress(instanceID, step, message.Key, message.Fallback, progress)
}

func findInstalledVersion(manifest *config.AppManifest, version string) (config.InstalledVersion, bool) {
	for _, installed := range manifest.InstalledVersions {
		if installed.Version == version {
			return installed, true
		}
	}
	return config.InstalledVersion{}, false
}

// DeployInstance deploys an instance using its recorded version.
func DeployInstance(ctx context.Context, instanceID string) error {
	manifest, err := config.LoadManifest()
	if err != nil {
		return err
	}
	instance, ok := manifest.Instances[instanceID]
	if !ok {
		return apperr.InstanceNotFound(instanceID)
	}
	return DeployInstanceWithVersion(ctx, instanceID, instance.Version, true)
}

// DeployInstanceWithVersion deploys an instance core, venv, dependencies,
// and WebUI for the target version.
func DeployInstanceWithVersion(ctx context.Context, instanceID, version string, ensureWebUI bool) error {
	if err := ValidateInstanceID(instanceID); err != nil {
		return err
	}
	slog.Debug("Deploying instance " + instanceID + " with version " + version)

	manifest, err := config.LoadManifest()
	if err != nil {
		return err
	}
	installed, ok := findInstalledVersion(&manifest, version)
	if !ok {
		return apperr.VersionNotFound(version)
	}
	if _, err := os.Stat(installed.ZipPath); err != nil {
		slog.Error("Version zip not found: " + redact.PathName(installed.ZipPath))
		return apperr.Io("Version zip file not found: " + redact.PathName(installed.ZipPath))
	}

	coreDir, err := paths.InstanceCoreDir(instanceID)
	if err != nil {
		return apperr.Io(err.Error())
	}
	venvDir, err := paths.InstanceVenvDir(instanceID)
	if err != nil {
		return apperr.Io(err.Error())
	}

	mainPy := filepath.Join(coreDir, "main.py")
	if _, err := os.Stat(mainPy); err != nil {
		if err := EmitDeployProgress(instanceID, "extract", "ExtractingCode", 10); err != nil {
			return err
		}
		if err := os.MkdirAll(coreDir, 0o755); err != nil {
			return apperr.Io("Failed to create core dir: " + err.Error())
		}
		if err := clearCoreExceptData(coreDir); err != nil {
			return err
		}
		if err := archive.ExtractZipFlat(installed.ZipPath, coreDir, archive.RejectSymlinks, archive.DefaultLimits()); err != nil {
			return err
		}
		if err := EmitDeployProgress(instanceID, "extract", "CodeExtracted", 30); err != nil {
			return err
		}
	}

	venvPython := paths.VenvPython(venvDir)
	if _, err := os.Stat(venvPython); err != nil {
		if err := EmitDeployProgress(instanceID, "venv", "CreatingVenv", 40); err != nil {
			return err
		}
		if err := component.CreateVenv(ctx, venvDir, version); err != nil {
			return err
		}
		if err := EmitDeployProgress(instanceID, "venv", "VenvCreated", 50); err != nil {
			return err
		}
	}

	if err := EmitDeployProgress(instanceID, "deps", "InstallingDeps", 60); err != nil {
		return err
	}
	if err := syncDependencies(ctx, instanceID, venvPython, coreDir); err != nil {
		return err
	}
	if err := EmitDeployProgress(instanceID, "deps", "DepsInstalled", 90); err != nil {
		return err
	}
	if ensureWebUI {
		return EnsureWebUIForVersion(ctx, instanceID, version)
	}
	return nil
}

// DeployInstanceCoreWithVersion deploys core and dependencies without
// provisioning the WebUI.
func DeployInstanceCoreWithVersion(ctx context.Context, instanceID, version string) error {
	return DeployInstanceWithVersion(ctx, instanceID, version, false)
}

// RepairInstance reinstalls an instance while optionally preserving selected
// data files.
func RepairInstance(ctx context.Context, instanceID string, scope RepairPreserveScope) error {
	if err := ValidateInstanceID(instanceID); err != nil {
		return err
	}
	manifest, err := config.LoadManifest()
	if err != nil {
		return err
	}
	instance, ok := manifest.Instances[instanceID]
	if !ok {
		return apperr.InstanceNotFound(instanceID)
	}
	version := instance.Version
	installed, ok := findInstalledVersion(&manifest, version)
	if !ok {
		return apperr.VersionNotFound(version)
	}
	if _, err := os.Stat(installed.ZipPath); err != nil {
		return apperr.Io("Version zip file not found: " + redact.PathName(installed.ZipPath))
	}
	if err := EmitDeployProgress(instanceID, "extract", "PreparingRepair", 5); err != nil {
		return err
	}

	coreDir, err := paths.InstanceCoreDir(instanceID)
	if err != nil {
		return apperr.Io(err.Error())
	}
	venvDir, err := paths.InstanceVenvDir(instanceID)
	if err != nil {
		return apperr.Io(err.Error())
	}
	clearStalePreserveDirs(instanceID)
	preserved, err := preserveSelectedData(instanceID, coreDir, scope)
	if err != nil {
		return err
	}
	if _, err := os.Stat(venvDir); err == nil {
		if err := os.RemoveAll(venvDir); err != nil {
			return apperr.Io("Failed to remove venv directory " + redact.PathName(venvDir) + ": " + err.Error())
		}
	}

	if scope == RepairDataDirectory {
		if err := os.MkdirAll(coreDir, 0o755); err != nil {
			return apperr.Io("Failed to create core dir: " + err.Error())
		}
		if err := clearCoreExceptData(coreDir); err != nil {
			return err
		}
	} else if _, err := os.Stat(coreDir); err == nil {
		if err := os.RemoveAll(coreDir); err != nil {
			return apperr.Io("Failed to remove core directory " + redact.PathName(coreDir) + ": " + err.Error())
		}
	}

	if err := DeployInstanceCoreWithVersion(ctx, instanceID, version); err != nil {
		return err
	}
	if preserved != nil {
		if err := EmitDeployProgress(instanceID, "restore", "RestoringPreservedData", 92); err != nil {
			return err
		}
		if err := restorePreservedData(coreDir, preserved); err != nil {
			return err
		}
		removePreserveDir(preserved.tempDir)
		if err := EmitDeployProgress(instanceID, "restore", "PreservedDataRestored", 95); err != nil {
			return err
		}
	}
	if err := EnsureWebUIForVersionAfterRestore(ctx, instanceID, version); err != nil {
		return err
	}
	if _, err := os.Stat(coreDir); err == nil {
		if err := clearPycacheRecursive(coreDir); err != nil {
			return err
		}
	}
	if _, err := os.Stat(venvDir); err == nil {
		if err := clearPycacheRecursive(venvDir); err != nil {
			return err
		}
	}
	if err := EmitDeployProgress(instanceID, "done", "RepairDone", 100); err != nil {
		return err
	}
	return nil
}

func clearCoreExceptData(coreDir string) error {
	if _, err := os.Stat(coreDir); err != nil {
		return nil
	}
	entries, err := os.ReadDir(coreDir)
	if err != nil {
		return apperr.Io("Failed to read core directory " + redact.PathName(coreDir) + ": " + err.Error())
	}
	for _, entry := range entries {
		if entry.Name() == "data" {
			continue
		}
		path := filepath.Join(coreDir, entry.Name())
		if entry.IsDir() {
			if err := os.RemoveAll(path); err != nil {
				return apperr.Io("Failed to clear directory " + redact.PathName(path) + ": " + err.Error())
			}
		} else if err := os.Remove(path); err != nil {
			return apperr.Io("Failed to clear file " + redact.PathName(path) + ": " + err.Error())
		}
	}
	return nil
}

type preservedItem struct {
	relativePath string
	tempPath     string
}

type preservedData struct {
	tempDir string
	items   []preservedItem
}

func preserveSelectedData(instanceID, coreDir string, scope RepairPreserveScope) (*preservedData, error) {
	if scope == RepairDataDirectory {
		return nil, nil
	}
	dataDir := filepath.Join(coreDir, "data")
	if _, err := os.Stat(dataDir); err != nil {
		return nil, nil
	}
	instanceDir, err := paths.InstanceDir(instanceID)
	if err != nil {
		return nil, apperr.Io(err.Error())
	}
	uuid, err := NewInstanceID(false)
	if err != nil {
		return nil, apperr.Io(err.Error())
	}
	tempDir := filepath.Join(instanceDir, ".repair-preserve-"+uuid)
	if err := os.MkdirAll(tempDir, 0o755); err != nil {
		return nil, apperr.Io("Failed to create repair preserve directory " + redact.PathName(tempDir) + ": " + err.Error())
	}
	items := make([]preservedItem, 0)
	for _, relative := range preserveRelativePaths(scope) {
		source := filepath.Join(dataDir, relative)
		if _, err := os.Stat(source); err != nil {
			continue
		}
		tempPath := filepath.Join(tempDir, relative)
		if err := copyPath(source, tempPath); err != nil {
			return nil, err
		}
		items = append(items, preservedItem{relativePath: relative, tempPath: tempPath})
	}
	return &preservedData{tempDir: tempDir, items: items}, nil
}

func preserveRelativePaths(scope RepairPreserveScope) []string {
	switch scope {
	case RepairConfigAndDataFiles:
		return []string{"config", "data_v4.db", "cmd_config.json", "mcp_server.json"}
	case RepairCoreConfigAndDataFiles:
		return []string{"data_v4.db", "cmd_config.json", "mcp_server.json"}
	case RepairDatabaseOnly:
		return []string{"data_v4.db"}
	default:
		return []string{}
	}
}

func copyPath(source, target string) error {
	info, err := os.Stat(source)
	if err != nil {
		return apperr.Io("Failed to read metadata " + redact.PathName(source) + ": " + err.Error())
	}
	if info.IsDir() {
		return copyDirRecursive(source, target)
	}
	if parent := filepath.Dir(target); parent != "" {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return apperr.Io("Failed to create directory " + redact.PathName(parent) + ": " + err.Error())
		}
	}
	if err := copyFile(source, target); err != nil {
		return apperr.Io("Failed to copy " + redact.PathName(source) + " to " + redact.PathName(target) + ": " + err.Error())
	}
	return nil
}

func copyFile(source, target string) error {
	content, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	return os.WriteFile(target, content, info.Mode().Perm())
}

func copyDirRecursive(source, target string) error {
	if err := os.MkdirAll(target, 0o755); err != nil {
		return apperr.Io("Failed to create directory " + redact.PathName(target) + ": " + err.Error())
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		return apperr.Io("Failed to read directory " + redact.PathName(source) + ": " + err.Error())
	}
	for _, entry := range entries {
		sourcePath := filepath.Join(source, entry.Name())
		targetPath := filepath.Join(target, entry.Name())
		info, err := entry.Info()
		if err != nil {
			return apperr.Io(err.Error())
		}
		if info.IsDir() {
			if err := copyDirRecursive(sourcePath, targetPath); err != nil {
				return err
			}
		} else if info.Mode().IsRegular() {
			if err := copyPath(sourcePath, targetPath); err != nil {
				return err
			}
		}
	}
	return nil
}

func restorePreservedData(coreDir string, preserved *preservedData) error {
	dataDir := filepath.Join(coreDir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return apperr.Io("Failed to create data dir: " + err.Error())
	}
	for _, item := range preserved.items {
		if err := copyPath(item.tempPath, filepath.Join(dataDir, item.relativePath)); err != nil {
			return err
		}
	}
	return nil
}

func removePreserveDir(tempDir string) {
	if err := os.RemoveAll(tempDir); err != nil && !os.IsNotExist(err) {
		slog.Warn("Failed to remove repair preserve directory " + redact.PathName(tempDir) + ": " + err.Error())
	}
}

func clearStalePreserveDirs(instanceID string) {
	instanceDir, err := paths.InstanceDir(instanceID)
	if err != nil {
		return
	}
	entries, err := os.ReadDir(instanceDir)
	if err != nil {
		if !os.IsNotExist(err) {
			slog.Warn("Failed to read instance directory " + redact.PathName(instanceDir) + " before repair: " + err.Error())
		}
		return
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".repair-preserve-") {
			removePreserveDir(filepath.Join(instanceDir, entry.Name()))
		}
	}
}

func clearStaleDashboardTempDirs(dataDir string) {
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		if !os.IsNotExist(err) {
			slog.Warn("Failed to read data directory " + redact.PathName(dataDir) + " before WebUI update: " + err.Error())
		}
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), ".dashboard-dist-") {
			continue
		}
		path := filepath.Join(dataDir, entry.Name())
		if err := os.RemoveAll(path); err != nil && !os.IsNotExist(err) {
			slog.Warn("Failed to remove stale dashboard temporary directory " + redact.PathName(path) + ": " + err.Error())
		}
	}
}

func syncDependencies(ctx context.Context, instanceID, venvPython, coreDir string) error {
	cfg, err := config.LoadConfig()
	if err != nil {
		return err
	}
	if cfg.UseUvForDeps {
		venvDir, err := paths.InstanceVenvDir(instanceID)
		if err != nil {
			return apperr.Io(err.Error())
		}
		if component.IsUVInstalled() {
			return component.UVSync(ctx, venvPython, venvDir, coreDir, &cfg)
		}
		if err := config.WithConfigMut(func(stored *config.AppConfig) error {
			stored.UseUvForDeps = false
			return nil
		}); err != nil {
			slog.Warn("Failed to persist uv fallback to pip: " + err.Error())
		}
	}
	requirementsPath := filepath.Join(coreDir, "requirements.txt")
	if _, err := os.Stat(requirementsPath); err != nil {
		return nil
	}
	return component.PipInstallRequirements(ctx, venvPython, coreDir, &cfg)
}

// EnsureWebUIForVersion provisions the WebUI distribution for an instance.
func EnsureWebUIForVersion(ctx context.Context, instanceID, version string) error {
	return ensureWebUIForVersionWithProgress(ctx, instanceID, version, 91, 93, 94)
}

// EnsureWebUIForVersionAfterRestore provisions the WebUI after a repair.
func EnsureWebUIForVersionAfterRestore(ctx context.Context, instanceID, version string) error {
	return ensureWebUIForVersionWithProgress(ctx, instanceID, version, 96, 97, 98)
}

func ensureWebUIForVersionWithProgress(ctx context.Context, instanceID, version string, p0, p1, p2 uint8) error {
	if err := ValidateInstanceID(instanceID); err != nil {
		return err
	}
	coreDir, err := paths.InstanceCoreDir(instanceID)
	if err != nil {
		return apperr.Io(err.Error())
	}
	dataDir := filepath.Join(coreDir, "data")
	distDir := filepath.Join(dataDir, "dist")
	clearStaleDashboardTempDirs(dataDir)
	versionFile := webuiVersionFile(distDir)
	if installed, ok := readTrimmed(versionFile); ok && versionsMatch(installed, version) {
		return nil
	}

	if err := EmitDeployProgress(instanceID, "webui", "DownloadingWebui", p0); err != nil {
		return err
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return apperr.Io("Failed to create data dir: " + err.Error())
	}
	cfg, err := config.LoadConfig()
	if err != nil {
		return err
	}
	settings, err := network.ProxySettings(&cfg)
	if err != nil {
		return err
	}
	client, err := launcherNet.BuildHTTPSDownloadClientWithProxy(settings)
	if err != nil {
		return err
	}
	urls := network.AstrbotDashboardArchiveURLs(&cfg, version)
	assetIntegrity := dashboardAssetIntegrity(ctx, client, version)
	zipPath := filepath.Join(dataDir, "dashboard.zip")
	uuid, err := NewInstanceID(false)
	if err != nil {
		return apperr.Io(err.Error())
	}
	tempDistDir := filepath.Join(dataDir, ".dashboard-dist-"+uuid)
	var lastError error
	installed := false

	for index, rawURL := range urls {
		if index > 0 {
			slog.Warn("Retrying WebUI download with fallback URL: " + redact.URLForLog(rawURL))
		}
		_ = os.Remove(zipPath)
		if err := clearDirIfExists(tempDistDir); err != nil {
			return err
		}
		var integrity *download.ExpectedIntegrity
		if assetIntegrity != nil && strings.HasSuffix(rawURL, assetIntegrity.assetName) {
			size := assetIntegrity.size
			integrity = &download.ExpectedIntegrity{Size: &size}
		}
		if err := download.DownloadFileVerified(ctx, client, rawURL, zipPath, integrity, nil); err != nil {
			slog.Warn("WebUI download failed for " + redact.URLForLog(rawURL) + ": " + redact.Text(err.Error()))
			lastError = apperr.Network("Failed to download WebUI from " + redact.URLForLog(rawURL) + ": " + redact.Text(err.Error()))
			continue
		}
		if err := EmitDeployProgress(instanceID, "webui", "ExtractingWebui", p1); err != nil {
			return err
		}
		if err := extractWebUIArchive(zipPath, tempDistDir, version); err != nil {
			slog.Warn("WebUI archive from " + redact.URLForLog(rawURL) + " is not usable: " + redact.Text(err.Error()))
			lastError = err
			continue
		}
		if err := replaceWebUIDist(distDir, tempDistDir); err != nil {
			lastError = err
			break
		}
		_ = os.Remove(zipPath)
		if err := EmitDeployProgress(instanceID, "webui", "WebuiReplaced", p2); err != nil {
			return err
		}
		installed = true
		break
	}
	_ = os.Remove(zipPath)
	if err := clearDirIfExists(tempDistDir); err != nil {
		return err
	}
	if installed {
		return nil
	}
	if lastError != nil {
		return lastError
	}
	return apperr.Network("No usable WebUI download URL")
}

func readTrimmed(path string) (string, bool) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	trimmed := strings.TrimSpace(string(content))
	if trimmed == "" {
		return "", false
	}
	return trimmed, true
}

type dashboardIntegrity struct {
	assetName string
	size      uint64
}

func dashboardAssetIntegrity(ctx context.Context, client *launcherNet.Client, version string) *dashboardIntegrity {
	assetName := "AstrBot-" + version + "-dashboard.zip"
	releases, err := github.FetchReleases(ctx, client, false)
	if err != nil {
		slog.Warn("Failed to load releases for the WebUI integrity check: " + redact.Text(err.Error()))
		return nil
	}
	for _, release := range releases {
		if release.TagName != version {
			continue
		}
		for _, asset := range release.Assets {
			if asset.Name == assetName {
				return &dashboardIntegrity{assetName: assetName, size: asset.Size}
			}
		}
		return nil
	}
	return nil
}

func extractWebUIArchive(zipPath, tempDistDir, version string) error {
	if err := archive.ExtractZipFlat(zipPath, tempDistDir, archive.RejectSymlinks, archive.DefaultLimits()); err != nil {
		return apperr.Io("Failed to extract WebUI: " + err.Error())
	}
	versionFile := webuiVersionFile(tempDistDir)
	installedVersion, ok := readTrimmed(versionFile)
	if !ok {
		return apperr.Io("Downloaded WebUI archive does not contain " + redact.PathName(versionFile))
	}
	if !versionsMatch(installedVersion, version) {
		return apperr.Io(fmt.Sprintf("Downloaded WebUI version %s does not match target version %s", installedVersion, version))
	}
	return nil
}

func replaceWebUIDist(distDir, tempDistDir string) error {
	parent := filepath.Dir(distDir)
	uuid, err := NewInstanceID(false)
	if err != nil {
		return apperr.Io(err.Error())
	}
	backupDistDir := filepath.Join(parent, ".dashboard-dist-backup-"+uuid)
	backupCreated := false
	if _, err := os.Stat(distDir); err == nil {
		if err := os.Rename(distDir, backupDistDir); err != nil {
			return apperr.Io("Failed to move existing WebUI directory " + redact.PathName(distDir) +
				" to backup " + redact.PathName(backupDistDir) + ": " + err.Error())
		}
		backupCreated = true
	}
	if err := os.Rename(tempDistDir, distDir); err != nil {
		if backupCreated {
			_ = os.RemoveAll(distDir)
			if rollbackErr := os.Rename(backupDistDir, distDir); rollbackErr != nil {
				return apperr.Io("Failed to replace WebUI " + redact.PathName(distDir) +
					" with " + redact.PathName(tempDistDir) + ": " + err.Error() +
					". Rollback from " + redact.PathName(backupDistDir) + " also failed: " + rollbackErr.Error())
			}
		}
		return apperr.Io("Failed to replace WebUI directory " + redact.PathName(distDir) +
			" with " + redact.PathName(tempDistDir) + ": " + err.Error())
	}
	if backupCreated {
		if err := clearDirIfExists(backupDistDir); err != nil {
			slog.Warn("WebUI update finished but cleaning the old backup failed: " + err.Error())
		}
	}
	return nil
}

func clearDirIfExists(path string) error {
	if err := os.RemoveAll(path); err != nil && !os.IsNotExist(err) {
		return apperr.Io("Failed to remove directory " + redact.PathName(path) + ": " + err.Error())
	}
	return nil
}

func webuiVersionFile(distDir string) string {
	return filepath.Join(distDir, "assets", "version")
}

func versionsMatch(installed, target string) bool {
	if strings.EqualFold(strings.TrimSpace(installed), strings.TrimSpace(target)) {
		return true
	}
	strip := func(value string) string {
		return strings.TrimLeft(strings.TrimSpace(value), "vV")
	}
	return strings.EqualFold(strip(installed), strip(target))
}
