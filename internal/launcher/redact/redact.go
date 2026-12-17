// Package redact keeps local paths, credentials, and signed URLs out of
// diagnostic logs.
package redact

import (
	"net/url"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	// DefaultPasswordLabel marks lines that carry an initial password; the
	// whole value after the label is dropped.
	DefaultPasswordLabel = "Initial password"

	unknownPath = "<path>"
	invalidURL  = "<invalid-url>"
)

// PathName returns only the final path component, which is enough to
// identify a file without exposing the user's directory layout.
func PathName(path string) string {
	name := filepath.Base(path)
	if name == "" || name == "." || name == string(filepath.Separator) {
		return unknownPath
	}
	return name
}

// URLForLog returns a URL with credentials, query parameters, and
// fragments removed. Downloads and proxy settings may carry signed query
// strings or passwords, so diagnostics keep only the scheme, host, port,
// and path.
func URLForLog(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" {
		return invalidURL
	}
	parsed.User = nil
	parsed.RawQuery = ""
	parsed.Fragment = ""
	parsed.RawFragment = ""
	return parsed.String()
}

// Text redacts startup passwords and embedded URLs from log messages and
// files. A line containing the password label keeps only the text before
// the label; the value itself never reaches the output.
func Text(text string) string {
	if !strings.Contains(text, DefaultPasswordLabel) {
		return redactURLs(text)
	}

	var output strings.Builder
	for len(text) > 0 {
		line, rest := splitInclusive(text, '\n')
		if prefix, _, found := strings.Cut(line, DefaultPasswordLabel); found {
			// Drop the whole value, independently of whether a credential
			// detector saw a username or can parse the password.
			output.WriteString(redactURLs(prefix))
			output.WriteString(DefaultPasswordLabel)
			output.WriteString(": [redacted]")
			output.WriteString(trailingNewlines(line))
		} else {
			output.WriteString(redactURLs(line))
		}
		text = rest
	}
	return output.String()
}

// redactURLs rewrites every URL-looking token through URLForLog.
func redactURLs(text string) string {
	var output strings.Builder
	remaining := text

	for {
		separator := strings.Index(remaining, "://")
		if separator < 0 {
			break
		}
		schemeStart := lastSchemeBoundary(remaining[:separator])
		output.WriteString(remaining[:schemeStart])

		candidate := remaining[schemeStart:]
		end := urlEnd(candidate)
		if end == 0 {
			// A separator without a usable scheme start: emit one rune and
			// keep scanning so the loop always advances.
			_, size := utf8.DecodeRuneInString(candidate)
			if size == 0 {
				break
			}
			output.WriteString(candidate[:size])
			remaining = candidate[size:]
			continue
		}

		output.WriteString(URLForLog(candidate[:end]))
		remaining = candidate[end:]
	}
	output.WriteString(remaining)
	return output.String()
}

// lastSchemeBoundary returns the index where the scheme before a "://"
// separator starts.
func lastSchemeBoundary(before string) int {
	for i := len(before); i > 0; {
		r, size := utf8.DecodeLastRuneInString(before[:i])
		if !isSchemeRune(r) {
			return i
		}
		i -= size
	}
	return 0
}

func isSchemeRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
		(r >= '0' && r <= '9') || r == '+' || r == '-' || r == '.'
}

// urlEnd returns the index of the first rune that cannot belong to a URL.
func urlEnd(candidate string) int {
	for i := 0; i < len(candidate); {
		r, size := utf8.DecodeRuneInString(candidate[i:])
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\v' || r == '\f' ||
			r == '"' || r == '\'' || r == '<' || r == '>' || r == ')' || r == ']' ||
			r == '}' || r == ',' || r == ';' {
			return i
		}
		i += size
	}
	return len(candidate)
}

// splitInclusive splits off the first line, keeping its newline.
func splitInclusive(text string, sep byte) (line string, rest string) {
	if index := strings.IndexByte(text, sep); index >= 0 {
		return text[:index+1], text[index+1:]
	}
	return text, ""
}

// trailingNewlines returns the line's trailing CR/LF characters.
func trailingNewlines(line string) string {
	return line[len(strings.TrimRightFunc(line, func(r rune) bool {
		return r == '\r' || r == '\n'
	})):]
}
