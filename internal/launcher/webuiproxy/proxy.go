// Package webuiproxy serves a local loopback reverse proxy for an instance
// WebUI and injects the all-frames tab-shortcut and WebUI-session bridges into
// HTML documents.
package webuiproxy

import (
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"
)

const maxInjectableHTMLBytes = 16 << 20

type replayReadCloser struct {
	reader io.Reader
	closer io.Closer
}

func (r *replayReadCloser) Read(p []byte) (int, error) {
	return r.reader.Read(p)
}

func (r *replayReadCloser) Close() error {
	return r.closer.Close()
}

const sessionBridgeTemplate = `(function () {
  if (window.parent === window) return;
  var origin = window.location.origin;
  if (!/^https?:\/\/(127\.0\.0\.1|localhost)(:\d+)?$/i.test(origin)) return;
  var ALLOWED_ORIGINS = __LAUNCHER_ORIGINS__;
  var apply = function (event) {
    if (ALLOWED_ORIGINS.indexOf(event.origin) === -1) return;
    var data = event.data;
    if (!data || data.type !== "astrbot-go-webui-session") return;
    if (typeof data.token !== "string" || !data.token) return;
    if (typeof data.username !== "string" || !data.username) return;
    window.removeEventListener("message", apply);
    ["change_pwd_hint", "md5_pwd_hint", "password_upgrade_required"].forEach(function (key) {
      try { localStorage.removeItem(key); } catch (e) {}
    });
    try { localStorage.setItem("user", data.username); } catch (e) {}
    try { localStorage.setItem("token", data.token); } catch (e) {}
    var hash = window.location.hash || "";
    if (/^#\/auth\/(login|setup)([/?]|$)/.test(hash)) window.location.hash = "/welcome";
  };
  window.addEventListener("message", apply);
})();`

const shortcutBridgeTemplate = `(function () {
  if (window.top === window) return;
  var SOURCE = "astrbot-launcher:tab-shortcut";
  var ALLOWED_ORIGINS = __LAUNCHER_ORIGINS__;
  function matchesTabShortcut(event) {
    if (!event.ctrlKey || event.altKey || event.metaKey) return false;
    if (event.key === "Tab" || event.key === "F4" || event.key === "PageUp" || event.key === "PageDown" ||
        event.key === "w" || event.key === "W" || event.key === "k" || event.key === "K") return true;
    return /^[1-9]$/.test(event.key);
  }
  window.addEventListener("keydown", function (event) {
    if (event.defaultPrevented || !matchesTabShortcut(event)) return;
    event.preventDefault();
    event.stopImmediatePropagation();
    ALLOWED_ORIGINS.forEach(function (targetOrigin) {
      window.top.postMessage({ source: SOURCE, key: event.key, shiftKey: event.shiftKey }, targetOrigin);
    });
  }, true);
})();`

// BridgeScript returns the combined frame bridge script.
func BridgeScript(origins []string) string {
	parts := make([]string, 0, len(origins))
	for _, origin := range origins {
		parts = append(parts, fmt.Sprintf("%q", origin))
	}
	originsJS := "[" + strings.Join(parts, ", ") + "]"
	return "<script>" + strings.ReplaceAll(sessionBridgeTemplate, "__LAUNCHER_ORIGINS__", originsJS) +
		"\n" + strings.ReplaceAll(shortcutBridgeTemplate, "__LAUNCHER_ORIGINS__", originsJS) + "</script>"
}

type serverEntry struct {
	target   string
	server   *http.Server
	url      string
	listener net.Listener
}

// Manager owns one loopback proxy per instance.
type Manager struct {
	mu      sync.Mutex
	servers map[string]*serverEntry
	origins []string
}

func NewManager() *Manager {
	return &Manager{servers: make(map[string]*serverEntry), origins: append([]string(nil), LauncherOrigins...)}
}

func (m *Manager) Ensure(instanceID, host string, port uint16) (string, error) {
	target := "http://" + net.JoinHostPort(host, fmt.Sprintf("%d", port))
	m.mu.Lock()
	defer m.mu.Unlock()
	if existing, ok := m.servers[instanceID]; ok && existing.target == target {
		return existing.url, nil
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("start webui proxy: %w", err)
	}
	targetURL, err := url.Parse(target)
	if err != nil {
		_ = listener.Close()
		return "", err
	}
	proxy := httputil.NewSingleHostReverseProxy(targetURL)
	proxy.Transport = &http.Transport{
		Proxy:                 nil,
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
		ResponseHeaderTimeout: 30 * time.Second,
	}
	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		req.Host = targetURL.Host
		req.Header.Del("Accept-Encoding")
	}
	bridge := BridgeScript(m.origins)
	proxy.ModifyResponse = func(resp *http.Response) error {
		contentType := strings.ToLower(resp.Header.Get("Content-Type"))
		if !strings.Contains(contentType, "text/html") {
			return nil
		}
		if resp.ContentLength > maxInjectableHTMLBytes {
			return nil
		}
		original := resp.Body
		body, err := io.ReadAll(io.LimitReader(original, maxInjectableHTMLBytes+1))
		if err != nil {
			return err
		}
		if len(body) > maxInjectableHTMLBytes {
			resp.Body = &replayReadCloser{
				reader: io.MultiReader(bytes.NewReader(body), original),
				closer: original,
			}
			return nil
		}
		_ = original.Close()
		text := string(body)
		lower := strings.ToLower(text)
		inject := bridge
		if idx := strings.Index(lower, "</head>"); idx >= 0 {
			text = text[:idx] + inject + text[idx:]
		} else if idx := strings.Index(lower, "<head>"); idx >= 0 {
			text = text[:idx+len("<head>")] + inject + text[idx+len("<head>"):]
		} else {
			text = inject + text
		}
		body = []byte(text)
		resp.Body = io.NopCloser(bytes.NewReader(body))
		resp.ContentLength = int64(len(body))
		resp.Header.Set("Content-Length", fmt.Sprintf("%d", len(body)))
		resp.Header.Del("Content-Encoding")
		return nil
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		slog.Debug("Embedded WebUI proxy request failed: " + err.Error())
		http.Error(w, "WebUI unavailable", http.StatusBadGateway)
	}
	server := &http.Server{Handler: proxy, ReadHeaderTimeout: 10 * time.Second}
	addr := listener.Addr().String()
	entry := &serverEntry{target: target, server: server, url: "http://" + addr + "/", listener: listener}
	if old, ok := m.servers[instanceID]; ok {
		_ = old.server.Close()
	}
	m.servers[instanceID] = entry
	go func() {
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			slog.Debug("Embedded WebUI proxy stopped: " + err.Error())
		}
	}()
	return entry.url, nil
}

// Shutdown stops all embedded WebUI proxies.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	entries := make([]*serverEntry, 0, len(m.servers))
	for _, entry := range m.servers {
		entries = append(entries, entry)
	}
	m.servers = make(map[string]*serverEntry)
	m.mu.Unlock()
	for _, entry := range entries {
		_ = entry.server.Close()
	}
}
