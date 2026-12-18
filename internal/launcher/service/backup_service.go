package service

import (
	"context"
	"errors"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/backup"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/i18n"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/tasks"
)

// BackupService exposes backup creation, hot backup, restore, and deletion.
type BackupService struct {
	process *process.ProcessManager
}

// NewBackupService creates a backup service backed by the shared process
// manager.
func NewBackupService(manager *process.ProcessManager) *BackupService {
	return &BackupService{process: manager}
}

// CreateBackup creates a backup for a stopped instance.
func (s *BackupService) CreateBackup(instanceID string, note *string) (string, error) {
	guard, err := s.process.AcquireGuard(instanceID)
	if err != nil {
		return "", err
	}
	defer guard.Release()
	spec := instanceTaskSpec(tasks.KindBackup, "tasks.titles.createBackup", instanceID)
	var path string
	err = tasks.ExecuteBlocking(context.Background(), spec, func(taskCtx tasks.TaskContext) error {
		p0 := uint8(0)
		if err := taskCtx.Progress(&p0, "backup", "progress.deploy.backingUpData", "正在备份数据…"); err != nil {
			return err
		}
		created, createErr := backup.CreateBackup(instanceID, false, note)
		if createErr != nil {
			return createErr
		}
		path = created
		p100 := uint8(100)
		return taskCtx.Progress(&p100, "done", "progress.deploy.dataBackupDone", "数据备份完成")
	})
	return path, err
}

// CreateHotBackup stops a running instance, backs it up, and restarts it.
func (s *BackupService) CreateHotBackup(instanceID string, note *string) (string, error) {
	wasRunning := false
	if info, ok := s.process.GetRuntimeInfo()[instanceID]; ok {
		switch info.Kind {
		case process.RuntimeLive:
			wasRunning = true
		case process.RuntimeStarting, process.RuntimeStopping:
			return "", apperr.Process("Instance " + instanceID + ": another operation is in progress")
		}
	}
	spec := instanceTaskSpec(tasks.KindBackup, "tasks.titles.hotBackup", instanceID)
	var path string
	err := tasks.Execute(context.Background(), spec, func(taskCtx tasks.TaskContext) error {
		stop := func() error {
			p10 := uint8(10)
			if err := taskCtx.Progress(&p10, "stop", "progress.deploy.stoppingInstance", "正在停止实例…"); err != nil {
				return err
			}
			return s.process.StopInstance(instanceID)
		}
		backupStep := func() (string, error) {
			p40 := uint8(40)
			if err := taskCtx.Progress(&p40, "backup", "progress.deploy.backingUpData", "正在备份数据…"); err != nil {
				return "", err
			}
			guard, err := s.process.AcquireGuard(instanceID)
			if err != nil {
				return "", err
			}
			defer guard.Release()
			return backup.CreateBackup(instanceID, false, note)
		}
		start := func() error {
			p80 := uint8(80)
			if err := taskCtx.Progress(&p80, "start", "progress.deploy.startingInstance", "正在启动实例…"); err != nil {
				return err
			}
			if _, err := s.process.StartInstance(instanceID); err != nil {
				return err
			}
			s.process.ClearCrashSignals(instanceID)
			return nil
		}
		resultPath, err := orchestrateHotBackup(wasRunning, stop, backupStep, start)
		if err == nil {
			path = resultPath
		}
		return err
	})
	return path, err
}

func orchestrateHotBackup(
	wasRunning bool,
	stop func() error,
	backupStep func() (string, error),
	start func() error,
) (string, error) {
	if !wasRunning {
		return backupStep()
	}
	if err := stop(); err != nil {
		return "", err
	}
	backupPath, backupErr := backupStep()
	startErr := start()
	locale := i18n.Current()
	switch {
	case backupErr == nil && startErr == nil:
		return backupPath, nil
	case backupErr != nil && startErr == nil:
		return "", backupErr
	case backupErr == nil && startErr != nil:
		return "", apperr.Process(locale.HotBackupRestartFailed(errorDetail(startErr)))
	default:
		return "", apperr.Backup(locale.HotBackupFailedAndRestartFailed(errorDetail(backupErr), errorDetail(startErr)))
	}
}

func errorDetail(err error) string {
	var appErr *apperr.Error
	if errors.As(err, &appErr) {
		if detail := appErr.Detail(); detail != "" {
			return detail
		}
	}
	return err.Error()
}

// RestoreBackup restores an instance from a backup archive.
func (s *BackupService) RestoreBackup(backupPath string) error {
	resolvedPath, metadata, err := backup.ResolveRestoreBackupInput(backupPath)
	if err != nil {
		return err
	}
	instanceID := metadata.InstanceID
	guard, err := s.process.AcquireGuard(instanceID)
	if err != nil {
		return err
	}
	defer guard.Release()
	spec := instanceTaskSpec(tasks.KindBackup, "tasks.titles.restoreBackup", instanceID)
	return tasks.ExecuteBlocking(context.Background(), spec, func(taskCtx tasks.TaskContext) error {
		p0 := uint8(0)
		if err := taskCtx.Progress(&p0, "restore", "progress.deploy.restoringData", "正在还原数据…"); err != nil {
			return err
		}
		if err := backup.RestoreBackupWithInput(resolvedPath, metadata); err != nil {
			return err
		}
		p100 := uint8(100)
		return taskCtx.Progress(&p100, "done", "progress.deploy.dataRestored", "数据还原完成")
	})
}

// DeleteBackup removes a backup archive.
func (s *BackupService) DeleteBackup(backupPath string) error {
	return backup.DeleteBackup(backupPath)
}
