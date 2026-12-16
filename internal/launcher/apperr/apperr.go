// Package apperr defines the backend error envelope shared with the
// frontend. Every error surfaced by a bound method serializes as
// `{"code": N, "payload": {...}}`; the numeric codes match the contract of
// the previous Rust backend (src-tauri/src/error.rs), so the frontend error
// translation keeps working unchanged.
package apperr

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Code identifies the error kind in the frontend error contract.
type Code uint32

const (
	CodeInstanceNotFound   Code = 1001
	CodeInstanceRunning    Code = 1002
	CodeInstanceNotRunning Code = 1003
	CodeVersionNotFound    Code = 1004
	CodeVersionInUse       Code = 1005
	CodeDownloadCancelled  Code = 1006
	CodeConfig             Code = 2001
	CodeIo                 Code = 2002
	CodeNetwork            Code = 2003
	CodePython             Code = 3001
	CodePythonNotInstalled Code = 3002
	CodeProcess            Code = 3003
	CodePortOccupied       Code = 3004
	CodeStartupTimeout     Code = 3005
	CodeProcessLocking     Code = 3006
	CodeInvalidHost        Code = 3007
	CodeBackup             Code = 4001
	CodeGitHub             Code = 4002
	CodeLauncherUpdate     Code = 5001
	CodeOther              Code = 9999
)

func (c Code) String() string {
	switch c {
	case CodeInstanceNotFound:
		return "InstanceNotFound"
	case CodeInstanceRunning:
		return "InstanceRunning"
	case CodeInstanceNotRunning:
		return "InstanceNotRunning"
	case CodeVersionNotFound:
		return "VersionNotFound"
	case CodeVersionInUse:
		return "VersionInUse"
	case CodeDownloadCancelled:
		return "DownloadCancelled"
	case CodeConfig:
		return "Config"
	case CodeIo:
		return "Io"
	case CodeNetwork:
		return "Network"
	case CodePython:
		return "Python"
	case CodePythonNotInstalled:
		return "PythonNotInstalled"
	case CodeProcess:
		return "Process"
	case CodePortOccupied:
		return "PortOccupied"
	case CodeStartupTimeout:
		return "StartupTimeout"
	case CodeProcessLocking:
		return "ProcessLocking"
	case CodeInvalidHost:
		return "InvalidHost"
	case CodeBackup:
		return "Backup"
	case CodeGitHub:
		return "GitHub"
	case CodeLauncherUpdate:
		return "LauncherUpdate"
	default:
		return "Other"
	}
}

// Kind returns the snake_case kind name used in the frontend task error
// contract.
func (c Code) Kind() string {
	switch c {
	case CodeInstanceNotFound:
		return "instance_not_found"
	case CodeInstanceRunning:
		return "instance_running"
	case CodeInstanceNotRunning:
		return "instance_not_running"
	case CodeVersionNotFound:
		return "version_not_found"
	case CodeVersionInUse:
		return "version_in_use"
	case CodeDownloadCancelled:
		return "download_cancelled"
	case CodeConfig:
		return "config"
	case CodeIo:
		return "io"
	case CodeNetwork:
		return "network"
	case CodePython:
		return "python"
	case CodePythonNotInstalled:
		return "python_not_installed"
	case CodeProcess:
		return "process"
	case CodePortOccupied:
		return "port_occupied"
	case CodeStartupTimeout:
		return "startup_timeout"
	case CodeProcessLocking:
		return "process_locking"
	case CodeInvalidHost:
		return "invalid_host"
	case CodeBackup:
		return "backup"
	case CodeGitHub:
		return "github"
	case CodeLauncherUpdate:
		return "launcher_update"
	default:
		return "other"
	}
}

// Error is an application error that can be serialized for the frontend.
type Error struct {
	code    Code
	payload map[string]string
}

// New creates an error carrying machine-readable payload fields.
func New(code Code, payload map[string]string) *Error {
	return &Error{code: code, payload: payload}
}

// WithDetail creates an error with a single "detail" key, or an empty
// payload when detail is empty.
func WithDetail(code Code, detail string) *Error {
	if detail == "" {
		return New(code, nil)
	}
	return New(code, map[string]string{"detail": detail})
}

// Code returns the error kind code.
func (e *Error) Code() Code { return e.code }

// Detail returns the primary user-facing detail, or "".
func (e *Error) Detail() string { return e.payload["detail"] }

// Payload returns the machine-readable fields, never nil for callers that
// mutate the map.
func (e *Error) Payload() map[string]string {
	if e.payload == nil {
		return map[string]string{}
	}
	return e.payload
}

// WithLogTail attaches a bounded, pre-redacted recent-log tail so the
// frontend can show what an instance printed last. The tail travels under
// the "log_tail" payload key, separate from the human-readable detail.
func (e *Error) WithLogTail(tail []string) *Error {
	if len(tail) > 0 {
		e.Payload()["log_tail"] = strings.Join(tail, "\n")
	}
	return e
}

func (e *Error) Error() string {
	if len(e.payload) == 0 {
		return e.code.String()
	}
	pairs := make([]string, 0, len(e.payload))
	for key, value := range e.payload {
		pairs = append(pairs, key+"="+value)
	}
	return e.code.String() + ": " + strings.Join(pairs, ", ")
}

// Kind constructors. Payload keys are part of the frontend contract; keep
// them aligned with the previous Rust backend.

func InstanceNotFound(id string) *Error {
	return New(CodeInstanceNotFound, map[string]string{"id": id})
}

func InstanceRunning() *Error { return New(CodeInstanceRunning, nil) }

func InstanceNotRunning() *Error { return New(CodeInstanceNotRunning, nil) }

func VersionNotFound(version string) *Error {
	return New(CodeVersionNotFound, map[string]string{"version": version})
}

func VersionInUse(version, instanceName string) *Error {
	return New(CodeVersionInUse, map[string]string{
		"version":  version,
		"instance": instanceName,
	})
}

func DownloadCancelled() *Error { return New(CodeDownloadCancelled, nil) }

// DownloadIntegrity reports a downloaded file that did not match its
// published size or checksum. The payload keeps machine-readable fields so
// the frontend can localize the message later; detail stays an English
// diagnostic.
func DownloadIntegrity(check, expected, actual string) *Error {
	return New(CodeNetwork, map[string]string{
		"reason":   "download_integrity",
		"check":    check,
		"expected": expected,
		"actual":   actual,
		"detail": fmt.Sprintf(
			"Download integrity check failed (%s): expected %s, got %s",
			check, expected, actual,
		),
	})
}

func Config(detail string) *Error { return WithDetail(CodeConfig, detail) }

func Io(detail string) *Error { return WithDetail(CodeIo, detail) }

func Network(detail string) *Error { return WithDetail(CodeNetwork, detail) }

func NetworkWithURL(url, detail string) *Error {
	return New(CodeNetwork, map[string]string{"url": url, "detail": detail})
}

func Python(detail string) *Error { return WithDetail(CodePython, detail) }

func PythonNotInstalled() *Error { return New(CodePythonNotInstalled, nil) }

func Process(detail string) *Error { return WithDetail(CodeProcess, detail) }

func ProcessLocking(detail string) *Error {
	return WithDetail(CodeProcessLocking, detail)
}

func PortOccupied(port uint16) *Error {
	return New(CodePortOccupied, map[string]string{"port": strconv.FormatUint(uint64(port), 10)})
}

func InvalidHost(host string) *Error { return WithDetail(CodeInvalidHost, host) }

func StartupTimeout() *Error { return New(CodeStartupTimeout, nil) }

func Backup(detail string) *Error { return WithDetail(CodeBackup, detail) }

func GitHub(detail string) *Error { return WithDetail(CodeGitHub, detail) }

func LauncherUpdate() *Error { return New(CodeLauncherUpdate, nil) }

func Other(detail string) *Error { return WithDetail(CodeOther, detail) }

// envelope is the wire shape shared with the frontend error translator.
type envelope struct {
	Code    Code              `json:"code"`
	Payload map[string]string `json:"payload"`
}

// Marshal serializes an *Error to the frontend envelope. Non-app errors
// return nil so Wails falls back to its default error handling.
func Marshal(err error) []byte {
	var appErr *Error
	if !errors.As(err, &appErr) {
		return nil
	}
	encoded, err := json.Marshal(envelope{Code: appErr.code, Payload: appErr.Payload()})
	if err != nil {
		// json.Marshal of this shape cannot fail; fall back rather than
		// panic on the error path.
		return nil
	}
	return encoded
}
