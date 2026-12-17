package diagnostics

import "testing"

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
