package backup

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/i18n"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

const (
	restoreStagingPrefix  = ".restore-staging-"
	restoreRollbackPrefix = ".restore-rollback-"
)

func randomID() string {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return fmt.Sprintf("%d", os.Getpid())
	}
	return hex.EncodeToString(buffer)
}

type dataSwap struct {
	coreDataDir     string
	stagingRoot     string
	rollbackDir     string
	hadPreviousData bool
	installed       bool
}

func (s *dataSwap) install() error {
	stagedDataDir := filepath.Join(s.stagingRoot, "data")
	info, err := os.Lstat(stagedDataDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return apperr.Backup("Failed to inspect staged data directory: " + err.Error())
	}
	if !info.IsDir() {
		return apperr.Backup(i18n.Current().BackupDataRootNotDir())
	}
	coreDir := filepath.Dir(s.coreDataDir)
	if err := os.MkdirAll(coreDir, 0o755); err != nil {
		return apperr.Backup("Failed to create instance core directory: " + err.Error())
	}
	if _, statErr := os.Stat(s.coreDataDir); statErr == nil {
		if err := os.Rename(s.coreDataDir, s.rollbackDir); err != nil {
			return apperr.Backup("Failed to move existing data aside: " + err.Error())
		}
		s.hadPreviousData = true
	}
	if err := os.Rename(stagedDataDir, s.coreDataDir); err != nil {
		if s.hadPreviousData {
			if rollbackErr := os.Rename(s.rollbackDir, s.coreDataDir); rollbackErr != nil {
				return apperr.Backup(fmt.Sprintf("Failed to install restored data (%v), and restoring the previous data also failed (%v). The previous data is kept in a temporary instance directory", err, rollbackErr))
			}
			s.hadPreviousData = false
		}
		_ = os.RemoveAll(s.stagingRoot)
		return apperr.Backup("Failed to install restored data: " + err.Error())
	}
	s.installed = true
	return nil
}

func removeDirLogged(path, label string) {
	if err := os.RemoveAll(path); err != nil && !os.IsNotExist(err) {
		slog.Warn("Failed to remove " + label + " " + redact.PathName(path) + ": " + err.Error())
	}
}

func (s *dataSwap) commit() {
	if s.hadPreviousData {
		removeDirLogged(s.rollbackDir, "previous instance data")
		s.hadPreviousData = false
	}
	removeDirLogged(s.stagingRoot, "restore staging directory")
	s.installed = false
}

func (s *dataSwap) rollback() error {
	if !s.installed {
		removeDirLogged(s.stagingRoot, "restore staging directory")
		return nil
	}
	displaced := filepath.Join(s.stagingRoot, "restored-data")
	if s.hadPreviousData {
		if err := os.Rename(s.coreDataDir, displaced); err != nil {
			return apperr.Backup("Failed to move restored data aside during rollback: " + err.Error())
		}
		if err := os.Rename(s.rollbackDir, s.coreDataDir); err != nil {
			if restoreErr := os.Rename(displaced, s.coreDataDir); restoreErr != nil {
				return apperr.Backup(fmt.Sprintf("Failed to restore previous data (%v), and restoring the restored data back also failed (%v)", err, restoreErr))
			}
			s.installed = false
			removeDirLogged(s.stagingRoot, "restore staging directory")
			return apperr.Backup("Failed to restore previous data: " + err.Error())
		}
		s.hadPreviousData = false
		s.installed = false
		removeDirLogged(s.stagingRoot, "restore staging directory")
		return nil
	}
	if err := os.Rename(s.coreDataDir, displaced); err != nil {
		return apperr.Backup("Failed to move restored data aside during rollback: " + err.Error())
	}
	s.installed = false
	removeDirLogged(s.stagingRoot, "restore staging directory")
	return nil
}

func removeStaleRestoreTempDirs(instanceDir string) {
	entries, err := os.ReadDir(instanceDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, restoreStagingPrefix) || strings.HasPrefix(name, restoreRollbackPrefix) {
			removeDirLogged(filepath.Join(instanceDir, name), "stale restore temporary directory")
		}
	}
}

func prepareDataSwap(backupPath, instanceDir, coreDir string) (*dataSwap, error) {
	removeStaleRestoreTempDirs(instanceDir)
	stagingRoot := filepath.Join(instanceDir, restoreStagingPrefix+randomID())
	if err := os.MkdirAll(stagingRoot, 0o755); err != nil {
		return nil, apperr.Backup("Failed to create restore staging directory: " + err.Error())
	}
	if err := extractBackupDataTo(backupPath, stagingRoot); err != nil {
		_ = os.RemoveAll(stagingRoot)
		return nil, err
	}
	rollbackDir := filepath.Join(instanceDir, restoreRollbackPrefix+randomID())
	swap := &dataSwap{
		coreDataDir: filepath.Join(coreDir, "data"),
		stagingRoot: stagingRoot,
		rollbackDir: rollbackDir,
	}
	if err := swap.install(); err != nil {
		_ = os.RemoveAll(stagingRoot)
		return nil, err
	}
	return swap, nil
}

// ResolveRestoreBackupInput resolves the requested backup and parses metadata.
func ResolveRestoreBackupInput(backupPath string) (string, Metadata, error) {
	slog.Info("Restoring backup from " + redact.PathName(backupPath))
	resolved, err := ResolveBackupPath(backupPath, true)
	if err != nil {
		return "", Metadata{}, err
	}
	metadata, err := readBackupMetadata(resolved)
	if err != nil {
		return "", Metadata{}, err
	}
	return resolved, metadata, nil
}

// RestoreBackup resolves, validates, and restores a backup archive.
func RestoreBackup(backupPath string) error {
	resolved, metadata, err := ResolveRestoreBackupInput(backupPath)
	if err != nil {
		return err
	}
	return RestoreBackupWithInput(resolved, metadata)
}

// RestoreBackupWithInput installs an already resolved backup into its
// recorded instance, rolling back the swap if the manifest update fails.
func RestoreBackupWithInput(backupPath string, metadata Metadata) error {
	instanceID := metadata.InstanceID
	if err := paths.ValidateInstanceID(instanceID); err != nil {
		return err
	}
	manifest, err := config.LoadManifest()
	if err != nil {
		return err
	}
	if _, ok := manifest.Instances[instanceID]; !ok {
		return apperr.InstanceNotFound(instanceID)
	}
	versionInstalled := false
	for _, installed := range manifest.InstalledVersions {
		if installed.Version == metadata.Version {
			versionInstalled = true
			break
		}
	}
	if !versionInstalled {
		return apperr.VersionNotFound(metadata.Version)
	}
	instanceDir, err := paths.InstanceDir(instanceID)
	if err != nil {
		return apperr.Io(err.Error())
	}
	coreDir, err := paths.InstanceCoreDir(instanceID)
	if err != nil {
		return apperr.Io(err.Error())
	}
	dataDir := filepath.Join(coreDir, "data")
	locale := i18n.Current()
	var safetyBackupPath string
	if info, statErr := os.Stat(dataDir); statErr == nil && info.IsDir() {
		path, backupErr := CreateSafetyBackup(instanceID)
		if backupErr != nil {
			return apperr.Backup(locale.BackupSafetyFailed(backupErr.Error()))
		}
		safetyBackupPath = path
		slog.Info("Created pre-restore safety backup " + redact.PathName(path))
	}
	swap, err := prepareDataSwap(backupPath, instanceDir, coreDir)
	if err != nil {
		return err
	}
	updateErr := config.WithManifestMut(func(record *config.AppManifest) error {
		instance, ok := record.Instances[instanceID]
		if !ok {
			return apperr.InstanceNotFound(instanceID)
		}
		updated := metadata.Version
		if err := validateVersionTag(updated); err != nil {
			return err
		}
		instance.Version = updated
		record.Instances[instanceID] = instance
		return nil
	})
	if updateErr != nil {
		note := locale.BackupSafetyNoteNone()
		if safetyBackupPath != "" {
			note = locale.BackupSafetyNote(filepath.Base(safetyBackupPath))
		}
		if rollbackErr := swap.rollback(); rollbackErr != nil {
			return apperr.Backup(locale.BackupVersionUpdateFailedRollbackFailed(updateErr.Error(), rollbackErr.Error(), note))
		}
		return apperr.Backup(locale.BackupVersionUpdateFailedRolledBack(updateErr.Error(), note))
	}
	swap.commit()
	if metadata.AutoGenerated {
		cleanupAutoBackup(backupPath, "restore")
	}
	return nil
}

// RestoreDataToInstance replaces the data directory of an instance from a
// backup without changing its recorded version.
func RestoreDataToInstance(backupPath, instanceID string) error {
	if err := paths.ValidateInstanceID(instanceID); err != nil {
		return err
	}
	resolved, err := ResolveBackupPath(backupPath, true)
	if err != nil {
		return err
	}
	metadata, err := readBackupMetadata(resolved)
	if err != nil {
		return err
	}
	if metadata.InstanceID != instanceID {
		return apperr.Backup(i18n.Current().BackupInstanceMismatch())
	}
	instanceDir, err := paths.InstanceDir(instanceID)
	if err != nil {
		return apperr.Io(err.Error())
	}
	coreDir, err := paths.InstanceCoreDir(instanceID)
	if err != nil {
		return apperr.Io(err.Error())
	}
	swap, err := prepareDataSwap(resolved, instanceDir, coreDir)
	if err != nil {
		return err
	}
	swap.commit()
	if metadata.AutoGenerated {
		cleanupAutoBackup(resolved, "data restore")
	}
	return nil
}

// DeleteBackup removes a backup archive from the backups directory.
func DeleteBackup(backupPath string) error {
	slog.Info("Deleting backup " + redact.PathName(backupPath))
	resolved, err := ResolveBackupPath(backupPath, false)
	if err != nil {
		return err
	}
	if err := os.Remove(resolved); err != nil && !os.IsNotExist(err) {
		return apperr.Backup("Failed to delete backup: " + err.Error())
	}
	return nil
}

func validateVersionTag(version string) error {
	if version == "" {
		return apperr.VersionNotFound(version)
	}
	for _, char := range version {
		isAlphaNum := (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9')
		if !isAlphaNum && char != '.' && char != '_' && char != '-' && char != '+' {
			return apperr.VersionNotFound(version)
		}
	}
	return nil
}
