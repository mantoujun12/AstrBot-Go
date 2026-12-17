// Package platform maps the running system onto the identifiers used by
// the runtime component downloads.
package platform

import (
	"fmt"
	"os/exec"
	"runtime"
)

// DiskCriticalBytes is the free-space floor required before instance data
// mutations are allowed.
const DiskCriticalBytes = 256 << 20

// IsLinux reports whether the launcher runs on Linux.
func IsLinux() bool {
	return runtime.GOOS == "linux"
}

// GetPythonArchTarget returns the python-build-standalone target for the
// running platform.
func GetPythonArchTarget() (string, error) {
	switch runtime.GOOS {
	case "windows":
		// The Windows binaries are universal: the x86_64 build runs on
		// aarch64 under emulation, matching the previous backend.
		return "x86_64-pc-windows-msvc", nil
	case "linux":
		switch runtime.GOARCH {
		case "amd64":
			return "x86_64-unknown-linux-gnu", nil
		case "arm64":
			return "aarch64-unknown-linux-gnu", nil
		case "arm":
			return "armv7-unknown-linux-gnueabihf", nil
		}
	case "darwin":
		switch runtime.GOARCH {
		case "amd64":
			return "x86_64-apple-darwin", nil
		case "arm64":
			return "aarch64-apple-darwin", nil
		}
	}
	return "", fmt.Errorf("Unsupported platform: %s %s", runtime.GOOS, runtime.GOARCH)
}

// GetNodejsOsArch returns the Node.js OS and architecture identifiers for
// the current platform.
func GetNodejsOsArch() (string, string, error) {
	os := ""
	switch runtime.GOOS {
	case "linux":
		os = "linux"
	case "darwin":
		os = "darwin"
	case "windows":
		os = "win"
	default:
		return "", "", fmt.Errorf("Unsupported OS for Node.js: %s", runtime.GOOS)
	}

	arch := ""
	switch runtime.GOARCH {
	case "amd64":
		arch = "x64"
	case "arm64":
		arch = "arm64"
	case "arm":
		arch = "armv7l"
	default:
		return "", "", fmt.Errorf("Unsupported architecture for Node.js: %s", runtime.GOARCH)
	}
	return os, arch, nil
}

// GetUvArchiveName returns the uv release archive filename for the current
// platform.
func GetUvArchiveName() (string, error) {
	switch runtime.GOOS {
	case "windows":
		if runtime.GOARCH == "amd64" {
			return "uv-x86_64-pc-windows-msvc.zip", nil
		}
		return "uv-aarch64-pc-windows-msvc.zip", nil
	case "linux":
		if runtime.GOARCH == "amd64" {
			return "uv-x86_64-unknown-linux-gnu.tar.gz", nil
		}
		return "uv-aarch64-unknown-linux-gnu.tar.gz", nil
	case "darwin":
		if runtime.GOARCH == "amd64" {
			return "uv-x86_64-apple-darwin.tar.gz", nil
		}
		return "uv-aarch64-apple-darwin.tar.gz", nil
	}
	return "", fmt.Errorf("Unsupported platform for uv: %s %s", runtime.GOOS, runtime.GOARCH)
}

// NodeArchiveExt mirrors the Node.js archive extension per platform.
func NodeArchiveExt() string {
	if runtime.GOOS == "windows" {
		return "zip"
	}
	return "tar.gz"
}

// GetPython310Asset returns the pinned final Python 3.10 build URL and
// version. Python 3.10 was removed from the moving latest-release window.
func GetPython310Asset() (string, string, error) {
	archTarget, err := GetPythonArchTarget()
	if err != nil {
		return "", "", err
	}
	const version = "3.10.22"
	const release = "20261009"
	url := "https://github.com/astral-sh/python-build-standalone/releases/download/" +
		release + "/cpython-" + version + "%2B" + release + "-" + archTarget +
		"-install_only_stripped.tar.gz"
	return url, version, nil
}

// HideWindow suppresses the console window for child processes.
func HideWindow(cmd *exec.Cmd) {
	hideWindow(cmd)
}
