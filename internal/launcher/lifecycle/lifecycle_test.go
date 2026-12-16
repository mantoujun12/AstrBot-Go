package lifecycle

import (
	"context"
	"testing"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
)

func TestCredentialDetectorRequiresKnownUsernameThenPassword(t *testing.T) {
	detector := &credentialsDetector{}
	if got := detector.pushLine("inst", "main", "Initial password: secret"); got != nil {
		t.Fatal("password before username should not emit credentials")
	}
	if got := detector.pushLine("inst", "main", "Initial username: admin"); got != nil {
		t.Fatal("unexpected username should not be accepted")
	}
	if got := detector.pushLine("inst", "main", "Initial username: astrbot"); got != nil {
		t.Fatal("missing password should not emit credentials")
	}
	got := detector.pushLine("inst", "main", "Initial password: \"secret\"。")
	if got == nil || got.Username != "astrbot" || got.Password != "secret" {
		t.Fatalf("credentials = %+v", got)
	}
}

func TestStartupMarkerDetection(t *testing.T) {
	if !isStartupCompletionLog("2026-01-01 | INFO | AstrBot started.") {
		t.Error("English marker not detected")
	}
	if !isStartupCompletionLog("AstrBot 启动完成") {
		t.Error("Chinese marker not detected")
	}
	if isStartupCompletionLog("still booting") {
		t.Error("unrelated line detected as startup")
	}
}

func TestProcessManagerFailedStartClearsSlot(t *testing.T) {
	manager := process.NewManager()
	manager.SetLauncher(func(ctx context.Context, instanceID string) (process.LaunchResult, error) {
		return process.LaunchResult{}, apperr.Process("boom")
	})
	if _, err := manager.StartInstance("inst"); err == nil {
		t.Fatal("failed launcher returned nil error")
	}
	if ids := manager.ActiveIDs(); len(ids) != 0 {
		t.Errorf("active ids after failure = %v", ids)
	}
	if info := manager.GetRuntimeInfo(); len(info) != 0 {
		t.Errorf("runtime info after failure = %v", info)
	}
}
