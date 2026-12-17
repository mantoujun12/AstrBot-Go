package service

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/backup"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/dashboard"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/desktop"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/i18n"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/instance"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/lockcheck"
	launcherNet "github.com/mantoujun12/AstrBot-Go/internal/launcher/net"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/network"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/proxy"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/tasks"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/webuiproxy"
)

func instanceTaskSpec(kind tasks.TaskKind, titleKey, instanceID string) tasks.TaskSpec {
	spec := tasks.NewTaskSpec(kind, titleKey)
	instanceName := instanceID
	if manifest, err := config.LoadManifest(); err == nil {
		if record, ok := manifest.Instances[instanceID]; ok {
			instanceName = record.Name
		}
	}
	spec.TitleArgs = map[string]string{"instance": instanceName}
	target := instanceID
	spec.TargetID = &target
	spec.DedupeTarget = true
	spec.Cancellable = false
	spec.InitialMessageKey = "tasks.status.running"
	spec.InitialMessage = "运行中"
	return spec
}

// InstanceService exposes instance record and lifecycle operations to the
// frontend.
type InstanceService struct {
	process    *process.ProcessManager
	webuiProxy *webuiproxy.Manager
}

// NewInstanceService creates the instance service backed by the shared
// process manager.
func NewInstanceService(manager *process.ProcessManager) *InstanceService {
	return &InstanceService{process: manager, webuiProxy: webuiproxy.NewManager()}
}

// CreateInstance registers a new instance record and creates its directory.
func (s *InstanceService) CreateInstance(name, version string, port uint16) error {
	return instance.CreateInstance(name, version, port)
}

// UpdateInstance applies instance settings or runs the version-change
// pipeline with task-center progress.
func (s *InstanceService) UpdateInstance(instanceID string, request instance.UpdateInstanceRequest) error {
	guard, err := s.process.AcquireGuard(instanceID)
	if err != nil {
		return err
	}
	defer guard.Release()

	versionChange := false
	if request.Version != nil {
		if manifest, loadErr := config.LoadManifest(); loadErr == nil {
			if record, ok := manifest.Instances[instanceID]; ok {
				versionChange = record.Version != *request.Version
			}
		}
	}
	if !versionChange {
		return instance.UpdateInstance(context.Background(), instanceID, request)
	}
	spec := instanceTaskSpec(tasks.KindDeploy, "tasks.titles.deployInstance", instanceID)
	return tasks.Execute(context.Background(), spec, func(taskCtx tasks.TaskContext) error {
		if err := taskCtx.CheckCancelled(); err != nil {
			return err
		}
		return instance.UpdateInstance(taskCtx.Context(), instanceID, request)
	})
}

func checkInstanceDataLock(instanceID string) error {
	if err := instance.ValidateInstanceID(instanceID); err != nil {
		return err
	}
	coreDir, err := paths.InstanceCoreDir(instanceID)
	if err != nil {
		return apperr.Io(err.Error())
	}
	dataDir := filepath.Join(coreDir, "data")
	if info, statErr := os.Stat(dataDir); statErr != nil || !info.IsDir() {
		return nil
	}
	files, err := lockcheck.CollectFilesForLockCheck(dataDir)
	if err != nil {
		return err
	}
	return lockcheck.EnsureTargetNotLocked(files)
}

// CheckLock verifies that the target instance data is not held open by
// another process before a destructive operation.
func (s *InstanceService) CheckLock(target string, instanceID *string, backupPath *string) error {
	locale := i18n.Current()
	switch target {
	case "instance_data", "backup_create", "instance_upgrade":
		if instanceID == nil || strings.TrimSpace(*instanceID) == "" {
			return apperr.Other(locale.CheckLockMissingInstance())
		}
		guard, err := s.process.AcquireGuard(*instanceID)
		if err != nil {
			return err
		}
		defer guard.Release()
		return checkInstanceDataLock(*instanceID)
	case "backup_restore":
		if backupPath == nil || strings.TrimSpace(*backupPath) == "" {
			return apperr.Other(locale.CheckLockMissingBackup())
		}
		_, metadata, err := backup.ResolveRestoreBackupInput(*backupPath)
		if err != nil {
			return err
		}
		guard, err := s.process.AcquireGuard(metadata.InstanceID)
		if err != nil {
			return err
		}
		defer guard.Release()
		return checkInstanceDataLock(metadata.InstanceID)
	default:
		return apperr.Other("Unknown lock check target: " + target)
	}
}

// DeleteInstance removes an instance record and its files, provided no
// lifecycle operation is in progress.
func (s *InstanceService) DeleteInstance(instanceID string) error {
	guard, err := s.process.AcquireGuard(instanceID)
	if err != nil {
		return err
	}
	defer guard.Release()

	result := instance.DeleteInstance(instanceID)
	s.process.ForgetRestartTracking(instanceID)
	desktop.Remove(instanceID)
	dashboard.Invalidate(instanceID)
	return result
}

// StartInstance launches a stopped instance and returns its runtime port.
func (s *InstanceService) StartInstance(instanceID string) (uint16, error) {
	spec := instanceTaskSpec(tasks.KindDeploy, "tasks.titles.deployInstance", instanceID)
	var port uint16
	err := tasks.Execute(context.Background(), spec, func(taskCtx tasks.TaskContext) error {
		if err := taskCtx.CheckCancelled(); err != nil {
			return err
		}
		startedPort, err := s.process.StartInstance(instanceID)
		if err != nil {
			return err
		}
		s.process.ClearCrashSignals(instanceID)
		port = startedPort
		return nil
	})
	return port, err
}

// StopInstance gracefully stops a running instance.
func (s *InstanceService) StopInstance(instanceID string) error {
	return s.process.StopInstance(instanceID)
}

// RestartInstance stops and relaunches an instance, returning its runtime
// port.
func (s *InstanceService) RestartInstance(instanceID string) (uint16, error) {
	spec := instanceTaskSpec(tasks.KindDeploy, "tasks.titles.deployInstance", instanceID)
	var port uint16
	err := tasks.Execute(context.Background(), spec, func(taskCtx tasks.TaskContext) error {
		if err := taskCtx.CheckCancelled(); err != nil {
			return err
		}
		startedPort, err := s.process.RestartInstance(instanceID)
		if err != nil {
			return err
		}
		s.process.ClearCrashSignals(instanceID)
		port = startedPort
		return nil
	})
	return port, err
}

// ClearInstanceData removes an instance's data directory while guarding it
// against concurrent lifecycle operations.
func (s *InstanceService) ClearInstanceData(instanceID string) error {
	guard, err := s.process.AcquireGuard(instanceID)
	if err != nil {
		return err
	}
	defer guard.Release()
	return instance.ClearInstanceData(instanceID)
}

// ClearInstanceVenv removes an instance's virtual environment while guarding
// it against concurrent lifecycle operations.
func (s *InstanceService) ClearInstanceVenv(instanceID string) error {
	guard, err := s.process.AcquireGuard(instanceID)
	if err != nil {
		return err
	}
	defer guard.Release()
	return instance.ClearInstanceVenv(instanceID)
}

// ClearPycache removes Python bytecode caches while guarding the instance
// against concurrent lifecycle operations.
func (s *InstanceService) ClearPycache(instanceID string) error {
	guard, err := s.process.AcquireGuard(instanceID)
	if err != nil {
		return err
	}
	defer guard.Release()
	return instance.ClearPycache(instanceID)
}

// OpenInstanceCoreFolder opens an instance's core directory in the OS file
// manager.
func (s *InstanceService) OpenInstanceCoreFolder(instanceID string) error {
	if err := instance.ValidateInstanceID(instanceID); err != nil {
		return err
	}
	coreDir, err := paths.InstanceCoreDir(instanceID)
	if err != nil {
		return apperr.Io(err.Error())
	}
	info, err := os.Stat(coreDir)
	if err != nil || !info.IsDir() {
		return apperr.Other(i18n.Current().InstanceCoreMissing())
	}
	app := application.Get()
	if app == nil {
		return apperr.Io("the Wails application is not running")
	}
	if err := app.Env.OpenFileManager(coreDir, false); err != nil {
		return apperr.Io(err.Error())
	}
	return nil
}

// RepairInstance reinstalls an instance while preserving the selected data.
func (s *InstanceService) RepairInstance(instanceID, preserveScope string) error {
	var scope instance.RepairPreserveScope
	switch instance.RepairPreserveScope(preserveScope) {
	case instance.RepairDataDirectory, instance.RepairConfigAndDataFiles,
		instance.RepairCoreConfigAndDataFiles, instance.RepairDatabaseOnly:
		scope = instance.RepairPreserveScope(preserveScope)
	default:
		return apperr.Other("Unknown repair preserve scope: " + preserveScope)
	}
	guard, err := s.process.AcquireGuard(instanceID)
	if err != nil {
		return err
	}
	defer guard.Release()
	spec := instanceTaskSpec(tasks.KindRepair, "tasks.titles.repairInstance", instanceID)
	return tasks.Execute(context.Background(), spec, func(taskCtx tasks.TaskContext) error {
		if err := taskCtx.CheckCancelled(); err != nil {
			return err
		}
		return instance.RepairInstance(taskCtx.Context(), instanceID, scope)
	})
}

// ListInstancePersonas lists instance persona rows.
func (s *InstanceService) ListInstancePersonas(instanceID string) ([]instance.InstancePersona, error) {
	dataDir, err := instance.GetInstanceDataDir(instanceID)
	if err != nil {
		return nil, err
	}
	return instance.ListPersonas(dataDir)
}

// SaveInstancePersonas applies persona deletes and upserts.
func (s *InstanceService) SaveInstancePersonas(instanceID string, upserts []instance.InstancePersona, deletes []string) error {
	guard, err := s.process.AcquireGuard(instanceID)
	if err != nil {
		return err
	}
	defer guard.Release()
	dataDir, err := instance.GetInstanceDataDir(instanceID)
	if err != nil {
		return err
	}
	return instance.SavePersonas(dataDir, upserts, deletes)
}

// ListInstanceCronJobs lists instance cron jobs.
func (s *InstanceService) ListInstanceCronJobs(instanceID string) ([]instance.InstanceCronJob, error) {
	dataDir, err := instance.GetInstanceDataDir(instanceID)
	if err != nil {
		return nil, err
	}
	return instance.ListCronJobs(dataDir)
}

// SaveInstanceCronJobs applies cron job deletes and upserts.
func (s *InstanceService) SaveInstanceCronJobs(instanceID string, upserts []instance.InstanceCronJob, deletes []string) error {
	guard, err := s.process.AcquireGuard(instanceID)
	if err != nil {
		return err
	}
	defer guard.Release()
	dataDir, err := instance.GetInstanceDataDir(instanceID)
	if err != nil {
		return err
	}
	return instance.SaveCronJobs(dataDir, upserts, deletes)
}

// ListInstancePersonaFolders lists persona folders when available.
func (s *InstanceService) ListInstancePersonaFolders(instanceID string) ([]instance.InstancePersonaFolder, error) {
	dataDir, err := instance.GetInstanceDataDir(instanceID)
	if err != nil {
		return nil, err
	}
	return instance.ListPersonaFolders(dataDir)
}

// ListInstanceKnowledgeBases lists knowledge bases and their sizes.
func (s *InstanceService) ListInstanceKnowledgeBases(instanceID string) ([]instance.InstanceKnowledgeBase, error) {
	dataDir, err := instance.GetInstanceDataDir(instanceID)
	if err != nil {
		return nil, err
	}
	return instance.ListKnowledgeBases(dataDir)
}

// DeleteInstanceKnowledgeBase removes a knowledge base row set and directory.
func (s *InstanceService) DeleteInstanceKnowledgeBase(instanceID, kbID string) error {
	guard, err := s.process.AcquireGuard(instanceID)
	if err != nil {
		return err
	}
	defer guard.Release()
	dataDir, err := instance.GetInstanceDataDir(instanceID)
	if err != nil {
		return err
	}
	return instance.DeleteKnowledgeBase(dataDir, kbID)
}

// CopyInstanceData copies selected data to target instances while holding all
// involved lifecycle guards.
func (s *InstanceService) CopyInstanceData(request instance.CopyInstanceDataRequest) error {
	guards := make([]*process.InstanceGuard, 0, 1+len(request.TargetInstanceIDs))
	guard, err := s.process.AcquireGuard(request.SourceInstanceID)
	if err != nil {
		return err
	}
	guards = append(guards, guard)
	for _, targetID := range request.TargetInstanceIDs {
		targetGuard, err := s.process.AcquireGuard(targetID)
		if err != nil {
			for _, held := range guards {
				held.Release()
			}
			return err
		}
		guards = append(guards, targetGuard)
	}
	defer func() {
		for _, held := range guards {
			held.Release()
		}
	}()
	return instance.CopyInstanceData(request)
}

// ListInstanceConfigFiles returns the editable config files for an instance.
func (s *InstanceService) ListInstanceConfigFiles(instanceID string) ([]instance.InstanceConfigFile, error) {
	dataDir, err := instance.GetInstanceDataDir(instanceID)
	if err != nil {
		return nil, err
	}
	return instance.ListConfigFiles(dataDir)
}

// ReadInstanceConfigFile reads one allow-listed instance config file.
func (s *InstanceService) ReadInstanceConfigFile(instanceID, name string) (string, error) {
	dataDir, err := instance.GetInstanceDataDir(instanceID)
	if err != nil {
		return "", err
	}
	return instance.ReadConfigFile(dataDir, name)
}

// WriteInstanceConfigFile validates and writes one instance config file while
// holding the lifecycle guard.
func (s *InstanceService) WriteInstanceConfigFile(instanceID, name, content string) error {
	guard, err := s.process.AcquireGuard(instanceID)
	if err != nil {
		return err
	}
	defer guard.Release()
	dataDir, err := instance.GetInstanceDataDir(instanceID)
	if err != nil {
		return err
	}
	return instance.WriteConfigFile(dataDir, name, content)
}

// GetInstanceResourceHistory returns retained resource samples for a live
// instance.
func (s *InstanceService) GetInstanceResourceHistory(instanceID string) ([]process.ResourceSample, error) {
	if err := instance.ValidateInstanceID(instanceID); err != nil {
		return nil, err
	}
	if s.process == nil {
		return []process.ResourceSample{}, nil
	}
	return s.process.GetResourceHistory(instanceID), nil
}

// CheckInstanceHealth runs the health checks for an instance.
func (s *InstanceService) CheckInstanceHealth(instanceID string) (instance.HealthReport, error) {
	if err := instance.ValidateInstanceID(instanceID); err != nil {
		return instance.HealthReport{}, err
	}
	manifest, err := config.LoadManifest()
	if err != nil {
		return instance.HealthReport{}, err
	}
	record, ok := manifest.Instances[instanceID]
	if !ok {
		return instance.HealthReport{}, apperr.InstanceNotFound(instanceID)
	}

	var runningPort *uint16
	isTransitioning := false
	if s.process != nil {
		if info, found := s.process.GetRuntimeInfo()[instanceID]; found {
			switch info.Kind {
			case process.RuntimeLive:
				port := info.Port
				runningPort = &port
			case process.RuntimeStarting, process.RuntimeStopping:
				isTransitioning = true
			}
		}
	}
	return instance.CheckInstanceHealth(instanceID, &record, runningPort, isTransitioning), nil
}

// GetResourceAlertThreshold reads the stored resource alert thresholds for
// an instance.
func (s *InstanceService) GetResourceAlertThreshold(instanceID string) (process.ResourceAlertThreshold, error) {
	return instance.GetResourceAlertThreshold(instanceID)
}

// SetResourceAlertThreshold stores resource alert thresholds and applies
// them to a live instance when one is running.
func (s *InstanceService) SetResourceAlertThreshold(instanceID string, thresholds process.ResourceAlertThreshold) error {
	if err := instance.SaveResourceAlertThreshold(instanceID, thresholds); err != nil {
		return err
	}
	if s.process != nil {
		s.process.SetLiveResourceThresholds(instanceID, thresholds)
	}
	return nil
}

// RebuildInstanceManifest rescans the data directory and rewrites the
// version and instance records. It refuses to run while instances are
// active.
func (s *InstanceService) RebuildInstanceManifest() (instance.RebuildInstanceManifestResult, error) {
	if s.process != nil && len(s.process.ActiveIDs()) != 0 {
		return instance.RebuildInstanceManifestResult{}, apperr.InstanceRunning()
	}
	return instance.RebuildInstanceManifestFromDisk()
}

// FetchPluginMarket fetches one page of the official plugin market.
func (s *InstanceService) FetchPluginMarket(page, pageSize *int64, search, category, sortBy *string) (instance.PluginMarketPage, error) {
	currentPage := int64(1)
	if page != nil {
		currentPage = *page
	}
	currentSize := int64(30)
	if pageSize != nil {
		currentSize = *pageSize
	}
	return instance.FetchPluginMarket(context.Background(), network.APIClient(), currentPage, currentSize, search, category, sortBy)
}

// ListInstancePlugins lists installed plugins.
func (s *InstanceService) ListInstancePlugins(instanceID string) ([]instance.InstancePlugin, error) {
	dataDir, err := instance.GetInstanceDataDir(instanceID)
	if err != nil {
		return nil, err
	}
	return instance.ListPlugins(dataDir)
}

// InstallInstancePlugin downloads and installs a plugin archive.
func (s *InstanceService) InstallInstancePlugin(instanceID string, request instance.PluginInstallRequest) (instance.InstancePlugin, error) {
	guard, err := s.process.AcquireGuard(instanceID)
	if err != nil {
		return instance.InstancePlugin{}, err
	}
	defer guard.Release()
	dataDir, err := instance.GetInstanceDataDir(instanceID)
	if err != nil {
		return instance.InstancePlugin{}, err
	}
	var settings *proxy.Settings
	if cfg, cfgErr := config.LoadConfig(); cfgErr == nil {
		if resolved, settingsErr := network.ProxySettings(&cfg); settingsErr == nil {
			settings = resolved
		}
	}
	client, err := launcherNet.BuildHTTPSDownloadClientWithProxy(settings)
	if err != nil {
		return instance.InstancePlugin{}, err
	}
	return instance.InstallPlugin(context.Background(), client, dataDir, request)
}

// SetInstancePluginEnabled toggles a plugin preference.
func (s *InstanceService) SetInstancePluginEnabled(instanceID, dirName string, enabled bool) error {
	guard, err := s.process.AcquireGuard(instanceID)
	if err != nil {
		return err
	}
	defer guard.Release()
	dataDir, err := instance.GetInstanceDataDir(instanceID)
	if err != nil {
		return err
	}
	return instance.SetPluginEnabled(dataDir, dirName, enabled)
}

// UninstallInstancePlugin removes a plugin and optional side data.
func (s *InstanceService) UninstallInstancePlugin(instanceID, dirName string, deleteConfig, deleteData bool) error {
	guard, err := s.process.AcquireGuard(instanceID)
	if err != nil {
		return err
	}
	defer guard.Release()
	dataDir, err := instance.GetInstanceDataDir(instanceID)
	if err != nil {
		return err
	}
	return instance.UninstallPlugin(dataDir, dirName, deleteConfig, deleteData)
}

// ListInstanceSkills lists local skills.
func (s *InstanceService) ListInstanceSkills(instanceID string) ([]instance.InstanceSkill, error) {
	dataDir, err := instance.GetInstanceDataDir(instanceID)
	if err != nil {
		return nil, err
	}
	return instance.ListSkills(dataDir), nil
}

func builtinStarsDir(instanceID string) (string, error) {
	coreDir, err := paths.InstanceCoreDir(instanceID)
	if err != nil {
		return "", err
	}
	return filepath.Join(coreDir, "astrbot", "builtin_stars"), nil
}

// ListInstancePluginSkills lists plugin and builtin-provided skills.
func (s *InstanceService) ListInstancePluginSkills(instanceID string) ([]instance.InstancePluginSkill, error) {
	dataDir, err := instance.GetInstanceDataDir(instanceID)
	if err != nil {
		return nil, err
	}
	builtinRoot, err := builtinStarsDir(instanceID)
	if err != nil {
		return nil, err
	}
	return instance.ListPluginSkills(dataDir, builtinRoot), nil
}

// ListInstanceSkillFiles lists one skill directory level.
func (s *InstanceService) ListInstanceSkillFiles(instanceID string, request instance.SkillFileRequest) ([]instance.SkillDirEntry, error) {
	dataDir, err := instance.GetInstanceDataDir(instanceID)
	if err != nil {
		return nil, err
	}
	builtinRoot, err := builtinStarsDir(instanceID)
	if err != nil {
		return nil, err
	}
	return instance.ListSkillFiles(dataDir, builtinRoot, request)
}

// ReadInstanceSkillFile reads one UTF-8 skill file.
func (s *InstanceService) ReadInstanceSkillFile(instanceID string, request instance.SkillFileRequest) (string, error) {
	dataDir, err := instance.GetInstanceDataDir(instanceID)
	if err != nil {
		return "", err
	}
	builtinRoot, err := builtinStarsDir(instanceID)
	if err != nil {
		return "", err
	}
	return instance.ReadSkillFile(dataDir, builtinRoot, request)
}

// WriteInstanceSkillFile writes one local skill file under the guard.
func (s *InstanceService) WriteInstanceSkillFile(instanceID string, request instance.SkillFileRequest, content string) error {
	guard, err := s.process.AcquireGuard(instanceID)
	if err != nil {
		return err
	}
	defer guard.Release()
	dataDir, err := instance.GetInstanceDataDir(instanceID)
	if err != nil {
		return err
	}
	builtinRoot, err := builtinStarsDir(instanceID)
	if err != nil {
		return err
	}
	return instance.WriteSkillFile(dataDir, builtinRoot, request, content)
}

// SetInstanceSkillEnabled toggles a local skill's active flag.
func (s *InstanceService) SetInstanceSkillEnabled(instanceID, name string, enabled bool) error {
	guard, err := s.process.AcquireGuard(instanceID)
	if err != nil {
		return err
	}
	defer guard.Release()
	dataDir, err := instance.GetInstanceDataDir(instanceID)
	if err != nil {
		return err
	}
	return instance.SetSkillActive(dataDir, name, enabled)
}

// DeleteInstanceSkill removes a local skill.
func (s *InstanceService) DeleteInstanceSkill(instanceID, name string) error {
	guard, err := s.process.AcquireGuard(instanceID)
	if err != nil {
		return err
	}
	defer guard.Release()
	dataDir, err := instance.GetInstanceDataDir(instanceID)
	if err != nil {
		return err
	}
	return instance.DeleteSkill(dataDir, name)
}

// InstallInstanceSkillZip imports skills from a local ZIP archive.
func (s *InstanceService) InstallInstanceSkillZip(instanceID string, request instance.SkillZipInstall) ([]string, error) {
	guard, err := s.process.AcquireGuard(instanceID)
	if err != nil {
		return nil, err
	}
	defer guard.Release()
	dataDir, err := instance.GetInstanceDataDir(instanceID)
	if err != nil {
		return nil, err
	}
	return instance.InstallSkillZip(dataDir, request)
}

// GetWebuiProxyUrl returns the loopback proxy URL for a hosted WebUI with the
// per-frame shortcut/session bridge scripts injected into HTML documents.
func (s *InstanceService) GetWebuiProxyUrl(instanceID string) (string, error) {
	if err := instance.ValidateInstanceID(instanceID); err != nil {
		return "", err
	}
	manifest, err := config.LoadManifest()
	if err != nil {
		return "", err
	}
	record, ok := manifest.Instances[instanceID]
	if !ok {
		return "", apperr.InstanceNotFound(instanceID)
	}
	host := instance.NormalizeInstanceHost(record.Host)
	port := record.Port
	if s.process != nil {
		if info, found := s.process.GetRuntimeInfo()[instanceID]; found && info.Kind == process.RuntimeLive && info.Port != 0 {
			port = info.Port
		}
	}
	if s.webuiProxy == nil {
		s.webuiProxy = webuiproxy.NewManager()
	}
	return s.webuiProxy.Ensure(instanceID, host, port)
}

func (s *InstanceService) shutdownWebuiProxy() {
	if s.webuiProxy != nil {
		s.webuiProxy.Shutdown()
	}
}

// ServiceShutdown stops all embedded WebUI proxies during app shutdown.
func (s *InstanceService) ServiceShutdown() error {
	s.shutdownWebuiProxy()
	return nil
}
