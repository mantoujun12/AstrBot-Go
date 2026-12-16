package webuiproxy

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func TestProxyInjectsBridgeIntoHTML(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, "<html><head><title>x</title></head><body>ok</body></html>")
	}))
	defer upstream.Close()
	parsed, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	_, portText, _ := net.SplitHostPort(parsed.Host)
	port, _ := strconv.ParseUint(portText, 10, 16)
	manager := NewManager()
	defer manager.Shutdown()
	proxyURL, err := manager.Ensure("inst", parsed.Hostname(), uint16(port))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(proxyURL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	text := string(body)
	if !strings.Contains(text, "astrbot-go-webui-session") || !strings.Contains(text, "astrbot-launcher:tab-shortcut") {
		t.Fatalf("bridge script missing from injected body: %s", text)
	}
}

func TestBridgeScriptIncludesBothBridgesAndOrigins(t *testing.T) {
	script := BridgeScript([]string{"wails://wails"})
	for _, needle := range []string{"astrbot-go-webui-session", "astrbot-launcher:tab-shortcut", "wails://wails"} {
		if !strings.Contains(script, needle) {
			t.Errorf("script missing %q", needle)
		}
	}
}
