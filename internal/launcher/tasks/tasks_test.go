package tasks

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
)

func tempManager(t *testing.T) *taskManager {
	t.Helper()
	dir := t.TempDir()
	return newTaskManager(func() (string, error) { return dir, nil })
}

func TestOutcomeStatusClassification(t *testing.T) {
	if outcomeStatus(nil, true) != StatusSucceeded {
		t.Error("successful work should succeed even after a late cancel")
	}
	if outcomeStatus(apperr.Other("boom"), true) != StatusCancelled {
		t.Error("cancelled token with error should map to cancelled")
	}
	if outcomeStatus(apperr.Other("boom"), false) != StatusFailed {
		t.Error("ordinary error should map to failed")
	}
	cancelled := apperr.DownloadCancelled()
	if outcomeStatus(cancelled, false) != StatusCancelled {
		t.Error("download_cancelled error should map to cancelled")
	}
}

func TestPersistedRecordsUseRootTasksFile(t *testing.T) {
	dir := t.TempDir()
	m := newTaskManager(func() (string, error) { return dir, nil })
	if _, _, err := m.register(context.Background(), NewTaskSpec(KindDeploy, "tasks.titles.deployInstance")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "tasks.json")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("tasks.json missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "tasks", "tasks.json")); !os.IsNotExist(err) {
		t.Error("nested tasks file should not exist")
	}
	reloaded := newTaskManager(func() (string, error) { return dir, nil })
	reloaded.load()
	if len(reloaded.records) != 1 {
		t.Fatalf("reloaded records = %d, want 1", len(reloaded.records))
	}
	if reloaded.records[0].Status != StatusInterrupted {
		t.Errorf("active persisted task status = %q, want interrupted", reloaded.records[0].Status)
	}
	if reloaded.records[0].MessageKey != "tasks.status.interrupted" {
		t.Errorf("message key = %q", reloaded.records[0].MessageKey)
	}
}

func TestManagerExecuteFinalizesAndFreesTarget(t *testing.T) {
	m := tempManager(t)
	// Use the manager directly to avoid the package-global store.
	spec := NewTaskSpec(KindDeploy, "tasks.titles.deployInstance")
	spec.DedupeTarget = true
	target := "inst-1"
	spec.TargetID = &target

	ctxValue, _, err := m.register(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if !m.hasActiveTaskForTarget(KindDeploy, target) {
		t.Fatal("active task did not hold its target")
	}
	m.finish(ctxValue.ID, nil)
	if m.hasActiveTaskForTarget(KindDeploy, target) {
		t.Fatal("target remained held after finish")
	}
	if m.records[0].Status != StatusSucceeded || m.records[0].Progress == nil || *m.records[0].Progress != 100 {
		t.Errorf("finished record = %+v", m.records[0])
	}
	if _, _, err := m.register(context.Background(), spec); err != nil {
		t.Fatalf("target was not freed: %v", err)
	}
}

func TestPanicFinalizesAsFailedProcessError(t *testing.T) {
	m := tempManager(t)
	ctxValue, _, err := m.register(context.Background(), NewTaskSpec(KindDeploy, "tasks.titles.deployInstance"))
	if err != nil {
		t.Fatal(err)
	}
	outcome := runTaskWork(ctxValue, func(TaskContext) error {
		panic("deploy exploded")
	})
	m.finish(ctxValue.ID, outcome)
	if m.records[0].Status != StatusFailed {
		t.Errorf("status = %q, want failed", m.records[0].Status)
	}
	if m.records[0].Error == nil || m.records[0].Error.Kind != "process" {
		t.Errorf("error = %+v, want process", m.records[0].Error)
	}
}

func TestCancelRequestsCancellationForCancellableTask(t *testing.T) {
	dir := t.TempDir()
	previous := global
	globalOnce = sync.Once{}
	global = newTaskManager(func() (string, error) { return dir, nil })
	_ = previous
	t.Cleanup(func() {
		globalOnce = sync.Once{}
		global = nil
	})

	done := make(chan error, 1)
	go func() {
		spec := NewTaskSpec(KindDeploy, "tasks.titles.deployInstance")
		spec.Cancellable = true
		spec.Pausable = true
		done <- Execute(context.Background(), spec, func(ctx TaskContext) error {
			time.Sleep(20 * time.Millisecond)
			return ctx.CheckCancelled()
		})
	}()
	// Wait until the task is registered.
	deadline := time.Now().Add(2 * time.Second)
	for {
		records := ListTasks()
		if len(records) == 1 {
			if err := RequestCancel(records[0].ID); err != nil {
				t.Fatal(err)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("task was not registered")
		}
		time.Sleep(2 * time.Millisecond)
	}
	if err := <-done; err == nil {
		t.Fatal("cancelled task returned nil error")
	}
	records := ListTasks()
	if len(records) != 1 || records[0].Status != StatusCancelled {
		t.Errorf("record = %+v, want cancelled", records)
	}
}
