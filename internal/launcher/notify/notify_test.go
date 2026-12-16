package notify

import "testing"

func TestGateStillControlsAlertAndCompletionVisibility(t *testing.T) {
	gate := Gate{master: true, alerts: true, completions: true}
	if !gate.Allows(Alert, true) {
		t.Fatal("resource alerts must ignore focus")
	}
	if gate.Allows(Completion, true) || !gate.Allows(Completion, false) {
		t.Fatal("completion notifications require an inactive window")
	}
	if (Gate{master: true, alerts: false, completions: true}).Allows(Alert, false) {
		t.Fatal("disabled resource alerts must be suppressed")
	}
	if (Gate{master: false, alerts: true, completions: true}).Allows(Completion, false) {
		t.Fatal("master switch must suppress completions")
	}
}
