package logbus

import (
	"io"
	"log/slog"
	"strings"
	"testing"
)

func TestSlogHandlerForwardsSystemLogs(t *testing.T) {
	dir := t.TempDir()
	previous := logsDirFn
	logsDirFn = func() (string, error) { return dir, nil }
	t.Cleanup(func() { logsDirFn = previous })
	if err := ResetSession(); err != nil {
		t.Fatal(err)
	}

	logger := slog.New(NewSlogHandler(slog.NewTextHandler(io.Discard, nil)))
	logger.Info("Launcher ready", "pid", 42)

	entries := ReadHistory("system", 10)
	if len(entries) != 1 {
		t.Fatalf("ReadHistory returned %d entries, want 1", len(entries))
	}
	if !strings.Contains(entries[0].Message, "Launcher ready") || !strings.Contains(entries[0].Message, "pid=42") {
		t.Fatalf("forwarded message = %q, want message and attributes", entries[0].Message)
	}
}
