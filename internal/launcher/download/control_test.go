package download

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestWaitForChangeBlocksUntilSignal(t *testing.T) {
	control, err := Acquire("wait-blocks-test")
	if err != nil {
		t.Fatal(err)
	}
	defer Release("wait-blocks-test")
	if err := control.Pause(); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	result := make(chan error, 1)
	go func() {
		result <- control.WaitForChange(ctx)
	}()

	select {
	case err := <-result:
		t.Fatalf("WaitForChange returned early while paused: err = %v", err)
	case <-time.After(150 * time.Millisecond):
	}

	if err := control.Resume(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("WaitForChange after resume err = %v, want nil", err)
		}
	case <-time.After(time.Second):
		t.Fatal("WaitForChange did not return after resume")
	}
}

func TestWaitForChangeReturnsOnResume(t *testing.T) {
	control, err := Acquire("wait-resume-test")
	if err != nil {
		t.Fatal(err)
	}
	defer Release("wait-resume-test")
	if err := control.Pause(); err != nil {
		t.Fatal(err)
	}

	result := make(chan error, 1)
	go func() {
		result <- control.WaitForChange(context.Background())
	}()

	time.Sleep(20 * time.Millisecond)
	if err := control.Resume(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("WaitForChange err = %v, want nil", err)
		}
	case <-time.After(time.Second):
		t.Fatal("WaitForChange did not return after resume")
	}
}

func TestWaitForChangeReturnsOnContextCancel(t *testing.T) {
	control, err := Acquire("wait-cancel-test")
	if err != nil {
		t.Fatal(err)
	}
	defer Release("wait-cancel-test")
	if err := control.Pause(); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		result <- control.WaitForChange(ctx)
	}()

	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("WaitForChange err = %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("WaitForChange did not return after context cancellation")
	}
}
