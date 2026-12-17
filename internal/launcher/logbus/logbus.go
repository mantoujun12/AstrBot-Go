// Package logbus dispatches redacted log entries to the event bus and
// persists them under <data_dir>/logs with bounded rotation.
package logbus

import (
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/events"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

const (
	maxLogFileBytes       = 5 * 1024 * 1024
	maxRotatedGenerations = 2
	maxPersistedLineChars = 8192
	recentCapPerSource    = 100
	tailMaxLineChars      = 300
	// DiagnosticTailLines is the number of recent lines attached to startup
	// failures and restart events.
	DiagnosticTailLines = 20
)

// LogEntry is the frontend log-entry event payload.
type LogEntry struct {
	Source    string `json:"source"`
	Level     string `json:"level"`
	Message   string `json:"message"`
	Timestamp string `json:"timestamp"`
}

type recentLine struct {
	timestamp string
	level     string
	message   string
}

var (
	writeMu  sync.Mutex
	recentMu sync.RWMutex
	recent   = map[string][]recentLine{}

	// logsDirFn resolves the persisted log directory; tests override it.
	logsDirFn = logsDir
)

// SanitizeSource validates a log source for use as a file name.
func SanitizeSource(source string) (string, bool) {
	trimmed := strings.TrimSpace(source)
	if trimmed == "" || len(trimmed) > 64 {
		return "", false
	}
	for _, ch := range trimmed {
		if !((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_') {
			return "", false
		}
	}
	return trimmed, true
}

func logsDir() (string, error) {
	dataDir, err := paths.DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dataDir, "logs"), nil
}

func currentLogPath(dir, source string) string {
	return filepath.Join(dir, source+".log")
}

func rotatedLogPath(dir, source string, generation int) string {
	return filepath.Join(dir, source+"."+strconv.Itoa(generation)+".log")
}

func truncateRunes(value string, limit int) string {
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	runes := []rune(value)
	return string(runes[:limit])
}

func formatLine(entry LogEntry) string {
	message := redact.Text(entry.Message)
	message = strings.NewReplacer("\n", " ", "\r", " ").Replace(message)
	message = truncateRunes(message, maxPersistedLineChars)
	return entry.Timestamp + "\t" + entry.Level + "\t" + message
}

func parseLine(source, line string) (LogEntry, bool) {
	parts := strings.SplitN(line, "\t", 3)
	if len(parts) != 3 || parts[0] == "" {
		return LogEntry{}, false
	}
	switch parts[1] {
	case "debug", "info", "warn", "error":
	default:
		return LogEntry{}, false
	}
	return LogEntry{
		Source:    source,
		Level:     parts[1],
		Message:   redact.Text(parts[2]),
		Timestamp: parts[0],
	}, true
}

func rotate(dir, source string) error {
	oldest := rotatedLogPath(dir, source, maxRotatedGenerations)
	if err := os.Remove(oldest); err != nil && !os.IsNotExist(err) {
		return err
	}
	for generation := maxRotatedGenerations - 1; generation >= 1; generation-- {
		from := rotatedLogPath(dir, source, generation)
		if _, err := os.Stat(from); err == nil {
			if err := os.Rename(from, rotatedLogPath(dir, source, generation+1)); err != nil {
				return err
			}
		}
	}
	return os.Rename(currentLogPath(dir, source), rotatedLogPath(dir, source, 1))
}

func appendToFile(entry LogEntry) {
	source, ok := SanitizeSource(entry.Source)
	if !ok {
		slog.Warn("Log persistence skipped an invalid source")
		return
	}
	dir, err := logsDirFn()
	if err != nil {
		slog.Warn("Log persistence failed to resolve the logs directory: " + err.Error())
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		slog.Warn("Log persistence failed to create the logs directory: " + err.Error())
		return
	}
	path := currentLogPath(dir, source)
	if info, err := os.Stat(path); err == nil && info.Size() >= maxLogFileBytes {
		if err := rotate(dir, source); err != nil {
			slog.Warn("Log persistence failed to rotate logs: " + err.Error())
			return
		}
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o666)
	if err != nil {
		slog.Warn("Log persistence failed to open " + redact.PathName(path) + ": " + err.Error())
		return
	}
	_, writeErr := file.WriteString(formatLine(entry) + "\n")
	closeErr := file.Close()
	if writeErr != nil {
		slog.Warn("Log persistence write failed: " + writeErr.Error())
	} else if closeErr != nil {
		slog.Warn("Log persistence close failed: " + closeErr.Error())
	}
}

func recordRecent(entry LogEntry) {
	source, ok := SanitizeSource(entry.Source)
	if !ok {
		return
	}
	recentMu.Lock()
	defer recentMu.Unlock()
	queue := recent[source]
	if len(queue) >= recentCapPerSource {
		queue = queue[len(queue)-recentCapPerSource+1:]
	}
	queue = append(queue, recentLine{timestamp: entry.Timestamp, level: entry.Level, message: entry.Message})
	recent[source] = queue
}

// EmitLog redacts and dispatches one log line to the event bus and disk.
func EmitLog(source, level, message string) {
	redacted := redact.Text(message)
	entry := LogEntry{
		Source:    source,
		Level:     level,
		Message:   redacted,
		Timestamp: time.Now().Format(time.RFC3339),
	}
	recordRecent(entry)
	writeMu.Lock()
	appendToFile(entry)
	writeMu.Unlock()
	events.Emit("log-entry", entry)
}

func formatTailLine(line recentLine) string {
	message := line.message
	if utf8.RuneCountInString(message) > tailMaxLineChars {
		message = truncateRunes(message, tailMaxLineChars) + "…"
	}
	return line.timestamp + " [" + strings.ToUpper(line.level) + "] " + message
}

// RecentTail returns the most recent redacted lines for a source, oldest
// first.
func RecentTail(source string, maxLines int) []string {
	clean, ok := SanitizeSource(source)
	if !ok {
		return []string{}
	}
	recentMu.RLock()
	queue := recent[clean]
	if len(queue) == 0 || maxLines <= 0 {
		recentMu.RUnlock()
		return []string{}
	}
	skip := len(queue) - maxLines
	if skip < 0 {
		skip = 0
	}
	tail := make([]string, 0, len(queue)-skip)
	for _, line := range queue[skip:] {
		tail = append(tail, formatTailLine(line))
	}
	recentMu.RUnlock()
	return tail
}

// ResetSession clears persisted log files and recent log tails so a new
// application start only reads logs written by the current process.
func ResetSession() error {
	dir, err := logsDirFn()
	if err != nil {
		return err
	}
	writeMu.Lock()
	defer writeMu.Unlock()

	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	var removeErr error
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".log") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) && removeErr == nil {
			slog.Warn("Failed to clear persisted log " + redact.PathName(path) + ": " + err.Error())
			removeErr = err
		}
	}

	recentMu.Lock()
	recent = map[string][]recentLine{}
	recentMu.Unlock()
	return removeErr
}

// ReadHistory returns the most recent persisted log entries for a source
// across rotation generations, oldest first.
func ReadHistory(source string, tailLines int) []LogEntry {
	clean, ok := SanitizeSource(source)
	if !ok {
		return []LogEntry{}
	}
	dir, err := logsDirFn()
	if err != nil {
		return []LogEntry{}
	}
	if tailLines <= 0 {
		return []LogEntry{}
	}
	pathsToRead := []string{currentLogPath(dir, clean)}
	for generation := 1; generation <= maxRotatedGenerations; generation++ {
		pathsToRead = append(pathsToRead, rotatedLogPath(dir, clean, generation))
	}
	collected := []LogEntry{}
	for _, path := range pathsToRead {
		if len(collected) >= tailLines {
			break
		}
		content, err := os.ReadFile(path)
		if err != nil {
			if !os.IsNotExist(err) {
				slog.Warn("Failed to read persisted log " + redact.PathName(path) + ": " + err.Error())
			}
			continue
		}
		older := make([]LogEntry, 0)
		for _, line := range strings.Split(string(content), "\n") {
			line = strings.TrimRight(line, "\r")
			if parsed, ok := parseLine(clean, line); ok {
				older = append(older, parsed)
			}
		}
		if len(older) == 0 {
			continue
		}
		collected = append(older, collected...)
	}
	if len(collected) > tailLines {
		collected = collected[len(collected)-tailLines:]
	}
	return collected
}
