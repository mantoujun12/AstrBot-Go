package apperr

import (
	"encoding/json"
	"testing"
)

func TestSerializationKeepsCodeAndPayloadShape(t *testing.T) {
	encoded := Marshal(Config("config record is unreadable"))
	if encoded == nil {
		t.Fatal("expected an envelope for an *Error")
	}
	var decoded struct {
		Code    int               `json:"code"`
		Payload map[string]string `json:"payload"`
	}
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("envelope is not valid JSON: %v", err)
	}
	if decoded.Code != 2001 {
		t.Errorf("code = %d, want 2001", decoded.Code)
	}
	if decoded.Payload["detail"] != "config record is unreadable" {
		t.Errorf("payload detail = %q", decoded.Payload["detail"])
	}
}

func TestEmptyDetailProducesAnEmptyPayload(t *testing.T) {
	encoded := Marshal(Other(""))
	var decoded struct {
		Payload map[string]string `json:"payload"`
	}
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("envelope is not valid JSON: %v", err)
	}
	if len(decoded.Payload) != 0 {
		t.Errorf("payload = %v, want empty", decoded.Payload)
	}
}

func TestMarshalFallsBackForForeignErrors(t *testing.T) {
	if got := Marshal(errString("boom")); got != nil {
		t.Errorf("Marshal = %s, want nil fallback", got)
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func TestLogTailTravelsUnderItsOwnKey(t *testing.T) {
	err := Process("instance exited").WithLogTail([]string{"line 1", "line 2"})
	if err.Detail() != "instance exited" {
		t.Errorf("detail = %q", err.Detail())
	}
	if err.Payload()["log_tail"] != "line 1\nline 2" {
		t.Errorf("log_tail = %q", err.Payload()["log_tail"])
	}
	if Process("x").WithLogTail(nil).Payload()["log_tail"] != "" {
		t.Error("an empty tail must not be attached")
	}
}

func TestDisplayIncludesKindAndPayloadPairs(t *testing.T) {
	if got := Config("bad").Error(); got != "Config: detail=bad" {
		t.Errorf("Error() = %q", got)
	}
	if got := InstanceRunning().Error(); got != "InstanceRunning" {
		t.Errorf("Error() = %q", got)
	}
}
