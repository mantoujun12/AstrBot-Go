package dashboard

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
)

func TestMain(m *testing.M) {
	root, err := os.MkdirTemp("", "astrbot-dashboard-test-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	home := filepath.Join(root, "home")
	configDir := filepath.Join(root, "config")
	dataDir := filepath.Join(root, "data")
	for _, dir := range []string{home, configDir, dataDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			_ = os.RemoveAll(root)
			os.Exit(1)
		}
	}
	_ = os.Setenv("HOME", home)
	_ = os.Setenv("USERPROFILE", home)
	_ = os.Setenv("XDG_CONFIG_HOME", configDir)
	_ = os.Setenv("AppData", configDir)
	if err := paths.SetDataDirOverride(dataDir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		_ = os.RemoveAll(root)
		os.Exit(1)
	}
	code := m.Run()
	_ = os.RemoveAll(root)
	os.Exit(code)
}

func TestEndpointForRequiresLiveInstance(t *testing.T) {
	const instanceID = "endpoint-live-test"
	if err := config.WithManifestMut(func(manifest *config.AppManifest) error {
		manifest.Instances[instanceID] = config.InstanceConfig{
			Name:    "Main",
			Version: "v4.0.0",
			Host:    config.DefaultInstanceHost,
			Port:    16180,
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	assertNotRunning := func(label string, manager *process.ProcessManager) {
		t.Helper()
		_, err := endpointFor(manager, instanceID)
		var appErr *apperr.Error
		if !errors.As(err, &appErr) || appErr.Code() != apperr.CodeInstanceNotRunning {
			t.Fatalf("%s: err = %v, want InstanceNotRunning", label, err)
		}
	}
	assertNotRunning("nil manager", nil)
	assertNotRunning("stopped manager", process.NewManager())

	manager := process.NewManager()
	manager.SetLauncher(func(ctx context.Context, id string) (process.LaunchResult, error) {
		return process.LaunchResult{Port: 16185, DashboardEnabled: true}, nil
	})
	if _, err := manager.StartInstance(instanceID); err != nil {
		t.Fatal(err)
	}
	endpoint, err := endpointFor(manager, instanceID)
	if err != nil {
		t.Fatalf("live instance rejected: %v", err)
	}
	if endpoint.port != 16185 {
		t.Errorf("endpoint port = %d, want live runtime port 16185", endpoint.port)
	}
	if endpoint.host != config.DefaultInstanceHost {
		t.Errorf("endpoint host = %q, want %q", endpoint.host, config.DefaultInstanceHost)
	}
}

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

func TestDashboardClientUsesConfigProxyForRemoteAndDirectForLoopback(t *testing.T) {
	cfg := config.DefaultAppConfig()
	cfg.ProxyURL = "http://proxy.example:8080"

	remote, err := newDashboardClient("dashboard.example.com", &cfg)
	if err != nil {
		t.Fatal(err)
	}
	remoteReq, err := http.NewRequest(http.MethodGet, "https://dashboard.example.com:6185/api/v1/chat", nil)
	if err != nil {
		t.Fatal(err)
	}
	remoteTransport, ok := remote.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("remote transport = %T, want *http.Transport", remote.Transport)
	}
	proxyURL, err := remoteTransport.Proxy(remoteReq)
	if err != nil || proxyURL == nil || proxyURL.String() != "http://proxy.example:8080" {
		t.Fatalf("remote proxy = %v, err = %v; want configured proxy", proxyURL, err)
	}

	loopback, err := newDashboardClient("127.0.0.1", &cfg)
	if err != nil {
		t.Fatal(err)
	}
	loopbackReq, err := http.NewRequest(http.MethodGet, "http://127.0.0.1:6185/api/v1/chat", nil)
	if err != nil {
		t.Fatal(err)
	}
	loopbackTransport, ok := loopback.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("loopback transport = %T, want *http.Transport", loopback.Transport)
	}
	proxyURL, err = loopbackTransport.Proxy(loopbackReq)
	if err != nil || proxyURL != nil {
		t.Fatalf("loopback proxy = %v, err = %v; want direct", proxyURL, err)
	}
}

func TestDashboardRedirectPolicyStaysOnSameOrigin(t *testing.T) {
	origin, err := http.NewRequest(http.MethodGet, "https://dashboard.example:6185/api/v1/chat", nil)
	if err != nil {
		t.Fatal(err)
	}
	sameOrigin, err := http.NewRequest(http.MethodGet, "https://dashboard.example:6185/api/v1/chat/next", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := dashboardRedirectPolicy(sameOrigin, []*http.Request{origin}); err != nil {
		t.Errorf("same-origin redirect rejected: %v", err)
	}
	crossOrigin, err := http.NewRequest(http.MethodGet, "https://evil.example/api/v1/chat", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := dashboardRedirectPolicy(crossOrigin, []*http.Request{origin}); !errors.Is(err, http.ErrUseLastResponse) {
		t.Errorf("cross-origin redirect = %v, want ErrUseLastResponse", err)
	}
	via := make([]*http.Request, maxRedirects+1)
	for index := range via {
		via[index] = origin
	}
	if err := dashboardRedirectPolicy(sameOrigin, via); !errors.Is(err, http.ErrUseLastResponse) {
		t.Errorf("over-budget redirect = %v, want ErrUseLastResponse", err)
	}
}

func TestDashboardScopeComparesCredentials(t *testing.T) {
	digest, err := dashboardPasswordDigest("secret")
	if err != nil {
		t.Fatal(err)
	}
	a := dashboardScope{
		baseURL:        "http://127.0.0.1:6185",
		username:       "admin",
		passwordDigest: digest,
	}
	b := a
	if !a.equal(b) {
		t.Fatal("identical scopes must match")
	}
	b.passwordDigest, err = dashboardPasswordDigest("different")
	if err != nil {
		t.Fatal(err)
	}
	if a.equal(b) {
		t.Fatal("changed password must start a new scope")
	}
	changedHost := a
	changedHost.baseURL = "http://127.0.0.1:6186"
	if a.equal(changedHost) {
		t.Fatal("changed port must start a new scope")
	}
}

func TestUploadMultipartPreservesValidatedMIME(t *testing.T) {
	body, formType, err := buildUploadMultipart("报告.txt", "text/plain; charset=utf-8", []byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	mediaType, params, err := mime.ParseMediaType(formType)
	if err != nil || mediaType != "multipart/form-data" {
		t.Fatalf("form content type = %q err=%v", formType, err)
	}
	reader := multipart.NewReader(strings.NewReader(string(body)), params["boundary"])
	part, err := reader.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	if part.Header.Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Errorf("part content type = %q", part.Header.Get("Content-Type"))
	}
	if part.FileName() != "报告.txt" {
		t.Errorf("part filename = %q", part.FileName())
	}
	content, err := io.ReadAll(part)
	if err != nil || string(content) != "hello" {
		t.Errorf("part content = %q err=%v", content, err)
	}
}
