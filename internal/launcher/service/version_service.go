package service

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/download"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/events"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/github"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/instance"
	launcherNet "github.com/mantoujun12/AstrBot-Go/internal/launcher/net"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/network"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/tasks"
)

type InstanceUpdateInfo struct {
	InstanceID     string  `json:"instance_id"`
	CurrentVersion string  `json:"current_version"`
	LatestVersion  *string `json:"latest_version"`
	State          string  `json:"state"`
	CheckEnabled   bool    `json:"check_enabled"`
}

type InstanceUpdateCheckResult struct {
	UpdateCheckEnabled bool                   `json:"update_check_enabled"`
	LatestRelease      *network.GitHubRelease `json:"latest_release"`
	Instances          []InstanceUpdateInfo   `json:"instances"`
}

// VersionService owns version downloads, removal, update checks, and discovery.
type VersionService struct {
	process *process.ProcessManager
}

func NewVersionService(manager *process.ProcessManager) *VersionService {
	return &VersionService{process: manager}
}

func validVersionTag(tag string) bool {
	tag = strings.TrimSpace(tag)
	if tag == "" || tag == "." || tag == ".." || len(tag) > 120 {
		return false
	}
	for _, r := range tag {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' || r == '+'
		if !ok {
			return false
		}
	}
	return true
}

func (s *VersionService) InstallVersion(release network.GitHubRelease) error {
	tag := strings.TrimSpace(release.TagName)
	if !validVersionTag(tag) {
		return apperr.VersionNotFound(tag)
	}
	spec := tasks.NewTaskSpec(tasks.KindDownload, "tasks.titles.downloadVersion")
	spec.TitleArgs = map[string]string{"version": tag}
	spec.TargetID = &tag
	spec.Cancellable = true
	spec.Pausable = true
	spec.DedupeTarget = true
	spec.ControlRef = &tag
	spec.InitialMessageKey = "progress.download.starting"
	spec.InitialMessage = "开始下载"
	return tasks.Execute(context.Background(), spec, func(taskCtx tasks.TaskContext) error {
		control, err := download.Acquire(tag)
		if err != nil {
			return err
		}
		defer download.Release(tag)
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
		versionsDir, err := paths.VersionsDir()
		if err != nil {
			return err
		}
		if err := os.MkdirAll(versionsDir, 0o755); err != nil {
			return apperr.Io("Failed to create versions dir: " + err.Error())
		}
		zipPath, err := paths.VersionZipPath(tag)
		if err != nil {
			return apperr.Io(err.Error())
		}
		opts := &download.Options{
			ID:      tag,
			Control: control,
			Emit: func(progress download.Progress) {
				events.Emit("download-progress", progress)
				_ = tasks.HandleDownloadProgress(taskCtx.ID, progress.Progress, progress.Step, progress.MessageKey, progress.Message)
			},
		}
		urls := network.AstrbotSourceArchiveURLs(&cfg, tag)
		if err := download.DownloadFileWithFallbacks(taskCtx.Context(), client, urls, zipPath, nil, opts); err != nil {
			return err
		}
		if info, statErr := os.Stat(zipPath); statErr == nil {
			downloaded := uint64(info.Size())
			total := uint64(info.Size())
			p100 := uint8(100)
			opts.Emit(download.Progress{
				ID: tag, Downloaded: downloaded, Total: &total,
				Progress: &p100, Step: "done", Message: download.MessageCompleted.Fallback(), MessageKey: download.MessageCompleted.Key(),
			})
		}
		installed := config.InstalledVersion{Version: tag, ZipPath: zipPath}
		return config.WithManifestMut(func(manifest *config.AppManifest) error {
			kept := manifest.InstalledVersions[:0]
			for _, item := range manifest.InstalledVersions {
				if item.Version != tag {
					kept = append(kept, item)
				}
			}
			manifest.InstalledVersions = append(kept, installed)
			return nil
		})
	})
}

func (s *VersionService) PauseVersionDownload(version string) error {
	return download.PauseControl(version)
}

func (s *VersionService) ResumeVersionDownload(version string) error {
	return download.ResumeControl(version)
}

func (s *VersionService) CancelVersionDownload(version string) error {
	download.CancelControl(version)
	return nil
}

func (s *VersionService) UninstallVersion(version string) error {
	if !validVersionTag(version) {
		return apperr.VersionNotFound(version)
	}
	if download.IsActive(version) {
		return apperr.Other("Cannot remove a version while its download is active")
	}
	if err := config.WithManifestMut(func(manifest *config.AppManifest) error {
		for _, inst := range manifest.Instances {
			if inst.Version == version {
				return apperr.VersionInUse(version, inst.Name)
			}
		}
		kept := manifest.InstalledVersions[:0]
		for _, item := range manifest.InstalledVersions {
			if item.Version != version {
				kept = append(kept, item)
			}
		}
		manifest.InstalledVersions = kept
		return nil
	}); err != nil {
		return err
	}
	zipPath, err := paths.VersionZipPath(version)
	if err != nil {
		return apperr.Io(err.Error())
	}
	if err := os.Remove(zipPath); err != nil && !os.IsNotExist(err) {
		return apperr.Io("Failed to remove version archive " + filepath.Base(zipPath) + ": " + err.Error())
	}
	return nil
}

func parseSemverVersion(value string) (string, bool) {
	trimmed := strings.TrimSpace(value)
	if strings.HasPrefix(trimmed, "v") || strings.HasPrefix(trimmed, "V") {
		trimmed = trimmed[1:]
	}
	core := trimmed
	if index := strings.IndexAny(core, "-+"); index >= 0 {
		core = core[:index]
	}
	if strings.Count(core, ".") != 2 {
		return "", false
	}
	candidate := "v" + trimmed
	if !semver.IsValid(candidate) {
		return "", false
	}
	return candidate, true
}

func latestStableRelease(releases []network.GitHubRelease) *network.GitHubRelease {
	var latest *network.GitHubRelease
	latestVersion := ""
	for i := range releases {
		if releases[i].Prerelease {
			continue
		}
		version, ok := parseSemverVersion(releases[i].TagName)
		if !ok || semver.Prerelease(version) != "" {
			continue
		}
		if latest == nil || semver.Compare(version, latestVersion) > 0 {
			release := releases[i]
			latest = &release
			latestVersion = version
		}
	}
	return latest
}

func (s *VersionService) CheckInstanceUpdates(forceRefresh bool) (InstanceUpdateCheckResult, error) {
	cfg, err := config.LoadConfig()
	if err != nil {
		return InstanceUpdateCheckResult{}, err
	}
	manifest, err := config.LoadManifest()
	if err != nil {
		return InstanceUpdateCheckResult{}, err
	}
	enabled := cfg.CheckInstanceUpdate
	var latest *network.GitHubRelease
	if enabled {
		releases, err := github.FetchReleases(context.Background(), network.APIClient(), forceRefresh)
		if err != nil {
			return InstanceUpdateCheckResult{}, err
		}
		latest = latestStableRelease(releases)
	}
	ids := make([]string, 0, len(manifest.Instances))
	for id := range manifest.Instances {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	infos := make([]InstanceUpdateInfo, 0, len(ids))
	latestVersion := ""
	var latestSemver string
	if latest != nil {
		latestVersion = latest.TagName
		latestSemver, _ = parseSemverVersion(latest.TagName)
	}
	for _, id := range ids {
		inst := manifest.Instances[id]
		checkEnabled := enabled && inst.CheckUpdateEnabled
		info := InstanceUpdateInfo{InstanceID: id, CurrentVersion: inst.Version, CheckEnabled: checkEnabled}
		if latest != nil {
			latestCopy := latestVersion
			info.LatestVersion = &latestCopy
		}
		if !checkEnabled {
			info.State = "disabled"
		} else if latest == nil || latestVersion == "" {
			info.State = "unknown"
		} else {
			currentSemver, okCurrent := parseSemverVersion(inst.Version)
			if latestSemver == "" || !okCurrent {
				info.State = "unknown"
			} else if semver.Compare(latestSemver, currentSemver) > 0 {
				info.State = "available"
			} else {
				info.State = "up_to_date"
			}
		}
		infos = append(infos, info)
	}
	return InstanceUpdateCheckResult{UpdateCheckEnabled: enabled, LatestRelease: latest, Instances: infos}, nil
}

func (s *VersionService) ListDiscoveredInstances() (instance.DiscoveredInstancesSnapshot, error) {
	return instance.DiscoverInstances(s.process)
}
