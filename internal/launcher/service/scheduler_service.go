package service

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/scheduler"
)

type scheduledActions struct {
	instances *InstanceService
	backups   *BackupService
}

func (a scheduledActions) ExecuteScheduledAction(action, instanceID string) error {
	switch action {
	case "start_instance":
		_, err := a.instances.StartInstance(instanceID)
		return err
	case "stop_instance":
		return a.instances.StopInstance(instanceID)
	case "backup":
		_, err := a.backups.CreateBackup(instanceID, nil)
		return err
	case "hot_backup":
		_, err := a.backups.CreateHotBackup(instanceID, nil)
		return err
	case "clear_cache":
		return a.instances.ClearPycache(instanceID)
	default:
		return apperr.Other("Unknown scheduled action: " + action)
	}
}

// SchedulerService exposes scheduled jobs and runs the due-job loop.
type SchedulerService struct {
	engine *scheduler.Engine
}

// NewSchedulerService creates the scheduler service wired to instance and
// backup actions.
func NewSchedulerService(instances *InstanceService, backups *BackupService) *SchedulerService {
	engine := scheduler.NewEngine()
	engine.SetExecutor(scheduledActions{instances: instances, backups: backups})
	return &SchedulerService{engine: engine}
}

// ServiceStartup initializes persisted schedules and starts the due-job loop.
func (s *SchedulerService) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	s.engine.Initialize()
	s.engine.Start()
	return nil
}

// ListScheduledJobs returns all persisted jobs.
func (s *SchedulerService) ListScheduledJobs() []scheduler.Job {
	return s.engine.List()
}

// SaveScheduledJob validates and stores a job.
func (s *SchedulerService) SaveScheduledJob(job scheduler.Job) ([]scheduler.Job, error) {
	return s.engine.Save(job)
}

// DeleteScheduledJob removes a job by id.
func (s *SchedulerService) DeleteScheduledJob(jobID string) ([]scheduler.Job, error) {
	return s.engine.Delete(jobID)
}

// SetScheduledJobEnabled toggles a job and recomputes its next run.
func (s *SchedulerService) SetScheduledJobEnabled(jobID string, enabled bool) ([]scheduler.Job, error) {
	return s.engine.SetEnabled(jobID, enabled)
}

// RunScheduledJobNow executes a job immediately.
func (s *SchedulerService) RunScheduledJobNow(jobID string) error {
	return s.engine.RunNow(jobID)
}
