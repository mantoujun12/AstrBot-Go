package logbus

import (
	"testing"
)

func TestClassifyLogLineParsesBannersAndTracebacks(t *testing.T) {
	cases := []struct {
		line   string
		stderr bool
		want   string
	}{
		{"2026-11-28 12:00:00.000 | INFO     | a:1 - ready", true, "info"},
		{"2026-11-28 12:00:00.000 | WARNING | a:1 - x", true, "warn"},
		{"[2026-11-28 12:00:00] [ERROR] broken", true, "error"},
		{"INFO:     Started server process [1234]", true, "info"},
		{"Traceback (most recent call last):", true, "error"},
		{"  File \"/app/main.py\", line 42, in run", true, "error"},
		{"ValueError: bad config", true, "error"},
		{"requests.exceptions.ConnectionError: refused", true, "error"},
		{"plain stderr", true, "warn"},
		{"plain stdout", false, "info"},
	}
	for _, tc := range cases {
		if got := ClassifyLogLine(tc.line, tc.stderr); got != tc.want {
			t.Errorf("ClassifyLogLine(%q, %v) = %q, want %q", tc.line, tc.stderr, got, tc.want)
		}
	}
}

func TestSanitizeSourceRejectsTraversalAndSeparators(t *testing.T) {
	for _, valid := range []string{"system", "abc123_X-y"} {
		if _, ok := SanitizeSource(valid); !ok {
			t.Errorf("SanitizeSource(%q) rejected a valid source", valid)
		}
	}
	for _, invalid := range []string{"", "   ", "..", "../etc/passwd", "a/b", `a\b`, "a.b", "a b"} {
		if _, ok := SanitizeSource(invalid); ok {
			t.Errorf("SanitizeSource(%q) accepted an invalid source", invalid)
		}
	}
}
