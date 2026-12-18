package component

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/archive"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/download"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/fsops"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/net"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/network"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

// DownloadProgressEmitter receives download progress events.
type DownloadProgressEmitter func(download.Progress)

// RuntimeClient builds an HTTPS-only client for runtime downloads. Downloads
// must not inherit the API client's 30-second total timeout.
func RuntimeClient(cfg *config.AppConfig) (*net.Client, error) {
	if cfg == nil {
		return net.BuildHTTPSDownloadClientWithProxy(nil)
	}
	settings, err := network.ProxySettings(cfg)
	if err != nil {
		return nil, err
	}
	return net.BuildHTTPSDownloadClientWithProxy(settings)
}

// ComponentArchive describes where a component archive comes from and how
// its integrity is checked.
type ComponentArchive struct {
	URLs         []string
	FileName     string
	ChecksumURLs []string
}

func installFromArchiveWithProgress(
	ctx context.Context,
	client *net.Client,
	archiveInfo ComponentArchive,
	targetDir string,
	archivePath string,
	format archive.Format,
	progressID string,
	emit DownloadProgressEmitter,
) error {
	parent := filepath.Dir(targetDir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return apperr.Io("Failed to create component parent dir " + redact.PathName(parent) + ": " + err.Error())
	}
	stagingDir, err := fsops.UniqueSiblingPath(targetDir, "staging")
	if err != nil {
		return apperr.Io(err.Error())
	}
	backupDir, err := fsops.UniqueSiblingPath(targetDir, "backup")
	if err != nil {
		return apperr.Io(err.Error())
	}
	archiveFileName := filepath.Base(archivePath)
	if archivePath == "" || archiveFileName == "." || archiveFileName == string(filepath.Separator) {
		return apperr.Io("Archive path " + redact.PathName(archivePath) + " has no file name")
	}
	stagedArchive := filepath.Join(stagingDir, archiveFileName)

	componentLock.Lock()
	clearErr := clearStaleStageDirs(parent, targetDir)
	componentLock.Unlock()
	if clearErr != nil {
		return clearErr
	}

	sha256 := download.ResolveExpectedSHA256(ctx, client, archiveInfo.ChecksumURLs, archiveInfo.FileName)
	integrity := &download.ExpectedIntegrity{SHA256: sha256}
	opts := &download.Options{
		ID: progressID,
		Emit: func(progress download.Progress) {
			if emit != nil {
				emit(progress)
			}
		},
	}
	if err := download.DownloadFileWithFallbacks(ctx, client, archiveInfo.URLs, stagedArchive, integrity, opts); err != nil {
		removeStageDir(stagingDir)
		return err
	}

	p99 := uint8(99)
	opts.EmitProgress(0, nil, &p99, nil, "extracting", download.MessageExtracting)

	componentLock.Lock()
	extractErr := extractStagedAndSwap(stagedArchive, stagingDir, targetDir, backupDir, format)
	componentLock.Unlock()
	if extractErr != nil {
		removeStageDir(stagingDir)
		return extractErr
	}

	p100 := uint8(100)
	opts.EmitProgress(0, nil, &p100, nil, "done", download.MessageInstalled)
	return nil
}

func extractStagedAndSwap(stagedArchive, stagingDir, targetDir, backupDir string, format archive.Format) error {
	var err error
	switch format {
	case archive.FormatZip:
		err = archive.ExtractZipFlat(stagedArchive, stagingDir, archive.AllowContainedSymlinks, archive.DefaultLimits())
	default:
		err = archive.ExtractTarGzFlat(stagedArchive, stagingDir, archive.AllowContainedSymlinks, archive.DefaultLimits())
	}
	if err != nil {
		return err
	}
	if err := os.Remove(stagedArchive); err != nil {
		slog.Warn("Failed to remove archive " + redact.PathName(stagedArchive) + ": " + err.Error())
	}
	return replaceComponentDir(targetDir, stagingDir, backupDir)
}

func replaceComponentDir(targetDir, stagingDir, backupDir string) error {
	backupCreated := false
	if _, err := os.Stat(targetDir); err == nil {
		if err := os.Rename(targetDir, backupDir); err != nil {
			return apperr.Io("Failed to move existing component dir " + redact.PathName(targetDir) +
				" to backup " + redact.PathName(backupDir) + ": " + err.Error())
		}
		backupCreated = true
	}

	if err := os.Rename(stagingDir, targetDir); err != nil {
		if backupCreated {
			_ = os.RemoveAll(targetDir)
			if rollbackErr := os.Rename(backupDir, targetDir); rollbackErr != nil {
				return apperr.Io("Failed to replace component dir " + redact.PathName(targetDir) +
					" with " + redact.PathName(stagingDir) + ": " + err.Error() +
					". Rollback from " + redact.PathName(backupDir) + " also failed: " + rollbackErr.Error())
			}
		}
		return apperr.Io("Failed to replace component dir " + redact.PathName(targetDir) +
			" with " + redact.PathName(stagingDir) + ": " + err.Error())
	}
	if backupCreated {
		if err := os.RemoveAll(backupDir); err != nil {
			slog.Warn("Failed to remove component backup " + redact.PathName(backupDir) + ": " + err.Error())
		}
	}
	return nil
}

func clearStaleStageDirs(parent, targetDir string) error {
	name := filepath.Base(targetDir)
	stagingPrefix := "." + name + ".staging-"
	backupPrefix := "." + name + ".backup-"
	entries, err := os.ReadDir(parent)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return apperr.Io("Failed to read component parent dir " + redact.PathName(parent) + ": " + err.Error())
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		entryName := entry.Name()
		path := filepath.Join(parent, entryName)
		switch {
		case strings.HasPrefix(entryName, stagingPrefix):
			removeStageDir(path)
		case strings.HasPrefix(entryName, backupPrefix):
			if _, statErr := os.Stat(targetDir); statErr == nil {
				removeStageDir(path)
			} else if renameErr := os.Rename(path, targetDir); renameErr != nil {
				slog.Warn("Failed to restore component backup " + redact.PathName(path) +
					" to " + redact.PathName(targetDir) + ": " + renameErr.Error())
			}
		}
	}
	return nil
}

func removeStageDir(path string) {
	if err := os.RemoveAll(path); err != nil && !os.IsNotExist(err) {
		slog.Warn("Failed to remove staging directory " + redact.PathName(path) + ": " + err.Error())
	}
}
