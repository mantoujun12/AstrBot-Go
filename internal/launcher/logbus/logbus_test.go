package logbus

import (
	"os"
	"path/filepath"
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

func TestResetSessionClearsBacklogAndHistoryReadsOnlyNewLogs(t *testing.T) {
	dir := t.TempDir()
	previous := logsDirFn
	logsDirFn = func() (string, error) { return dir, nil }
	t.Cleanup(func() { logsDirFn = previous })

	staleFiles := []string{
		filepath.Join(dir, "system.log"),
		filepath.Join(dir, "system.1.log"),
		filepath.Join(dir, "inst-1.log"),
	}
	for _, path := range staleFiles {
		if err := os.WriteFile(path, []byte("2020-01-01T00:00:00Z\tinfo\tstale rust log\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	recordRecent(LogEntry{Source: "system", Level: "info", Message: "stale recent"})
	if got := ReadHistory("system", 10); len(got) != 2 {
		t.Fatalf("precondition: ReadHistory returned %d entries, want 2", len(got))
	}

	if err := ResetSession(); err != nil {
		t.Fatal(err)
	}
	for _, path := range staleFiles {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("stale log %s still exists: %v", filepath.Base(path), err)
		}
	}
	if got := RecentTail("system", 10); len(got) != 0 {
		t.Errorf("RecentTail after reset = %v, want empty", got)
	}
	if got := ReadHistory("system", 10); len(got) != 0 {
		t.Errorf("ReadHistory after reset = %v, want empty", got)
	}

	EmitLog("system", "info", "fresh log")
	entries := ReadHistory("system", 10)
	if len(entries) != 1 || entries[0].Message != "fresh log" {
		t.Fatalf("ReadHistory after new log = %+v, want one fresh entry", entries)
	}
	if tail := RecentTail("system", 10); len(tail) != 1 || tail[0] == "" {
		t.Errorf("RecentTail after new log = %v, want one entry", tail)
	}
}
