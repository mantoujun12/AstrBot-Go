package webuiproxy

import (
	"bytes"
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

func TestProxyPreservesOversizeChunkedHTMLBody(t *testing.T) {
	const endMarker = "<!--END-STREAM-MARKER-->"
	prefix := []byte("<html><head><title>large</title></head><body>")
	fill := bytes.Repeat([]byte("a"), maxInjectableHTMLBytes+64*1024)
	suffix := []byte(endMarker)
	expected := make([]byte, 0, len(prefix)+len(fill)+len(suffix))
	expected = append(expected, prefix...)
	expected = append(expected, fill...)
	expected = append(expected, suffix...)

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		flusher, _ := w.(http.Flusher)
		_, _ = w.Write(prefix)
		if flusher != nil {
			flusher.Flush()
		}
		const chunk = 64 * 1024
		for offset := 0; offset < len(fill); offset += chunk {
			end := offset + chunk
			if end > len(fill) {
				end = len(fill)
			}
			if _, err := w.Write(fill[offset:end]); err != nil {
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		_, _ = w.Write(suffix)
		if flusher != nil {
			flusher.Flush()
		}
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
	proxyURL, err := manager.Ensure("large", parsed.Hostname(), uint16(port))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(proxyURL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.ContentLength > maxInjectableHTMLBytes {
		t.Fatalf("unexpected oversized content length %d", resp.ContentLength)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if len(body) != len(expected) {
		t.Fatalf("body length = %d, want %d (truncated or altered)", len(body), len(expected))
	}
	if !bytes.HasSuffix(body, []byte(endMarker)) {
		t.Fatal("streamed body end marker missing")
	}
	if !bytes.Equal(body, expected) {
		t.Fatal("over-limit HTML body was modified")
	}
}

func TestProxyInjectsChunkedHTMLUnderLimit(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		flusher, _ := w.(http.Flusher)
		_, _ = io.WriteString(w, "<html><head></head><body>small</body></html>")
		if flusher != nil {
			flusher.Flush()
		}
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
	proxyURL, err := manager.Ensure("small-chunked", parsed.Hostname(), uint16(port))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(proxyURL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if !strings.Contains(text, "astrbot-go-webui-session") || !strings.Contains(text, "small") {
		t.Fatalf("chunked small HTML was not injected correctly: %s", text)
	}
}
