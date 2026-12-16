package dashboard

import "testing"

func TestProxyTargetValidation(t *testing.T) {
	valid := []struct{ method, path string }{
		{"GET", "/api/v1/chat/sessions"},
		{"POST", "/api/v1/chat/sessions"},
		{"PATCH", "/api/v1/chat/sessions/1"},
		{"DELETE", "/api/v1/chat/sessions/1"},
		{"GET", "/api/v1/chat/sessions?q=x"},
		{"GET", "/api/v1/providers"},
		{"GET", "/api/v1/configs"},
	}
	for _, tc := range valid {
		if err := validateProxyTarget(tc.method, tc.path); err != nil {
			t.Errorf("valid %s %s rejected: %v", tc.method, tc.path, err)
		}
	}
	invalid := []struct{ method, path string }{
		{"POST", "/api/v1/providers"},
		{"GET", "/api/plugins"},
		{"GET", "//evil.example/api/v1/chat"},
		{"GET", "/api/v1/chat/%2e%2e/plugins"},
		{"GET", "/api/v1/chat/..%2fplugins"},
		{"GET", "/api/v1/chat\\..\\plugins"},
	}
	for _, tc := range invalid {
		if err := validateProxyTarget(tc.method, tc.path); err == nil {
			t.Errorf("invalid %s %s accepted", tc.method, tc.path)
		}
	}
}

func TestMediaPathValidation(t *testing.T) {
	if err := validateMediaPath("/api/v1/files/abc/content"); err != nil {
		t.Fatalf("attachment media rejected: %v", err)
	}
	if err := validateMediaPath("/api/v1/files/content?filename=a.png"); err != nil {
		t.Fatalf("filename media rejected: %v", err)
	}
	if err := validateMediaPath("/api/v1/files/content"); err == nil {
		t.Fatal("missing filename query accepted")
	}
	if err := validateMediaPath("/api/v1/files/../content"); err == nil {
		t.Fatal("traversal accepted")
	}
}

func TestSSEParserAndMapping(t *testing.T) {
	parser := &sseParser{}
	payloads := parser.push([]byte(": heartbeat\n\ndata: {\"type\":\"plain\",\"data\":\"hi\"}\n\n"))
	if len(payloads) != 1 {
		t.Fatalf("payloads = %v", payloads)
	}
	event, ok := mapSSEData(payloads[0])
	if !ok || event.Type != "delta" || event.Text != "hi" {
		t.Fatalf("event = %+v ok=%v", event, ok)
	}
	evt, ok := mapSSEData(`{"type":"agent_stats","data":{"tokens":3}}`)
	if !ok || evt.Type != "agent_stats" {
		t.Fatalf("stats event = %+v ok=%v", evt, ok)
	}
	evt, ok = mapSSEData(`{"type":"end"}`)
	if !ok || evt.Type != "done" {
		t.Fatalf("end event = %+v ok=%v", evt, ok)
	}
}

func TestNormalizeHostAndLoopback(t *testing.T) {
	if got := normalizeHost("localhost"); got != "127.0.0.1" {
		t.Errorf("localhost -> %q", got)
	}
	if got := normalizeHost("0.0.0.0"); got != "127.0.0.1" {
		t.Errorf("0.0.0.0 -> %q", got)
	}
	if !isLoopbackHost("127.0.0.1") || !isLoopbackHost("::1") || isLoopbackHost("192.168.1.2") {
		t.Error("loopback detection mismatch")
	}
}

func TestDashboardScopeComparesCredentialsWithoutHashing(t *testing.T) {
	a := dashboardScope{baseURL: "http://127.0.0.1:6185", username: "admin", password: "secret"}
	b := a
	if !a.equal(b) {
		t.Fatal("identical scopes must match")
	}
	b.password = "different"
	if a.equal(b) {
		t.Fatal("changed password must start a new scope")
	}
}
