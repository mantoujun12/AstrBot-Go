package logbus

import "strings"

func levelFromToken(token string) (string, bool) {
	switch token {
	case "TRACE", "DEBUG":
		return "debug", true
	case "INFO", "SUCCESS":
		return "info", true
	case "WARNING", "WARN":
		return "warn", true
	case "ERROR", "CRITICAL":
		return "error", true
	default:
		return "", false
	}
}

func loguruLevel(line string) (string, bool) {
	firstPipe := strings.IndexByte(line, '|')
	if firstPipe < 0 {
		return "", false
	}
	rest := line[firstPipe+1:]
	fieldEnd := strings.IndexByte(rest, '|')
	if fieldEnd < 0 {
		fieldEnd = len(rest)
	}
	return levelFromToken(strings.TrimSpace(rest[:fieldEnd]))
}

func bracketedLevel(line string) (string, bool) {
	offset := 0
	for offset < len(line) {
		openRel := strings.IndexByte(line[offset:], '[')
		if openRel < 0 {
			return "", false
		}
		open := offset + openRel
		for _, ch := range line[:open] {
			if !((ch >= '0' && ch <= '9') || ch == '[' || ch == ']' || ch == ' ' ||
				ch == '-' || ch == ':' || ch == '.' || ch == ',' || ch == '/' || ch == '_') {
				return "", false
			}
		}
		closeRel := strings.IndexByte(line[open+1:], ']')
		if closeRel < 0 {
			return "", false
		}
		close := open + 1 + closeRel
		if level, ok := levelFromToken(strings.TrimSpace(line[open+1 : close])); ok {
			return level, true
		}
		offset = close + 1
	}
	return "", false
}

func prefixedLevel(line string) (string, bool) {
	trimmed := strings.TrimLeftFunc(line, func(r rune) bool { return r == ' ' || r == '\t' })
	colon := strings.IndexByte(trimmed, ':')
	if colon < 0 {
		return "", false
	}
	return levelFromToken(strings.TrimSpace(trimmed[:colon]))
}

func isTracebackLine(line string) bool {
	trimmed := strings.TrimLeftFunc(line, func(r rune) bool { return r == ' ' || r == '\t' })
	if strings.HasPrefix(trimmed, "Traceback (most recent call last)") {
		return true
	}
	if strings.HasPrefix(trimmed, "File \"") && strings.Contains(trimmed, "\", line ") {
		return true
	}
	if len(line) != len(trimmed) {
		return false
	}
	token := trimmed
	if index := strings.IndexAny(token, ": \t"); index >= 0 {
		token = token[:index]
	}
	parts := strings.Split(token, ".")
	name := parts[len(parts)-1]
	return strings.HasSuffix(name, "Error") || strings.HasSuffix(name, "Exception")
}

// ClassifyLogLine parses one raw process output line into debug, info, warn,
// or error.
func ClassifyLogLine(line string, fromStderr bool) string {
	if level, ok := loguruLevel(line); ok {
		return level
	}
	if level, ok := bracketedLevel(line); ok {
		return level
	}
	if level, ok := prefixedLevel(line); ok {
		return level
	}
	if isTracebackLine(line) {
		return "error"
	}
	if fromStderr {
		return "warn"
	}
	return "info"
}
