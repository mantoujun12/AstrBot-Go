package diagnostics

import (
	"testing"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
)

func TestRedactProxyURLStripsCredentials(t *testing.T) {
	cases := map[string]string{
		"http://alice:secret@proxy.example:8080/path?key=1": "http://proxy.example:8080/path",
		"alice:secret@proxy.example:8080":                   "***@proxy.example:8080",
		"proxy.example":                                     "proxy.example",
		"":                                                  "",
	}
	for raw, want := range cases {
		if got := redactProxyURL(raw); got != want {
			t.Errorf("redactProxyURL(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestRedactConfigSnapshotStripsURLCredentials(t *testing.T) {
	cfg := config.AppConfig{
		GitHubProxy:   "https://github-user:ghp_token@ghproxy.example/https://github.com/org/repo",
		ProxyURL:      "http://alice:secret@proxy.example:8080/path",
		ProxyPassword: "plaintext-password",
		PyPIMirror:    "https://pypi-user:pypi-token@pypi.example/simple",
		NodejsMirror:  "https://node-user:node-token@nodejs.example/dist/",
		NpmRegistry:   "https://npm-user:npm-token@npm.example/registry/",
		PythonMirror:  "https://python-user:python-token@python.example/ftp/",
		UvMirror:      "npm-user:uv-token@uv.example:8443/simple",
	}
	got := redactConfigSnapshot(cfg)
	if got.ProxyPassword != "" {
		t.Errorf("ProxyPassword = %q, want empty", got.ProxyPassword)
	}
	checks := map[string]struct{ got, want string }{
		"GitHubProxy":  {got.GitHubProxy, "https://ghproxy.example/https://github.com/org/repo"},
		"ProxyURL":     {got.ProxyURL, "http://proxy.example:8080/path"},
		"PyPIMirror":   {got.PyPIMirror, "https://pypi.example/simple"},
		"NodejsMirror": {got.NodejsMirror, "https://nodejs.example/dist/"},
		"NpmRegistry":  {got.NpmRegistry, "https://npm.example/registry/"},
		"PythonMirror": {got.PythonMirror, "https://python.example/ftp/"},
		"UvMirror":     {got.UvMirror, "***@uv.example:8443/simple"},
	}
	for field, check := range checks {
		if check.got != check.want {
			t.Errorf("%s = %q, want %q", field, check.got, check.want)
		}
	}
}

func TestClassifyLogFileNameStrictly(t *testing.T) {
	cases := []struct {
		name    string
		source  string
		current bool
		ok      bool
	}{
		{"system.log", "system", true, true},
		{"system.2.log", "system", false, true},
		{"abc123.log", "abc123", true, true},
		{"../escape.log", "", false, false},
		{"a b.log", "", false, false},
		{"system.log.bak", "", false, false},
		{"system.0.log", "", false, false},
	}
	for _, tc := range cases {
		source, current, ok := classifyLogFileName(tc.name)
		if source != tc.source || current != tc.current || ok != tc.ok {
			t.Errorf("classifyLogFileName(%q) = (%q,%v,%v)", tc.name, source, current, ok)
		}
	}
}
