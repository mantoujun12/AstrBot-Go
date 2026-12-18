package platform

import (
	"runtime"
	"testing"
)

func TestPlatformArchTargetsAreNonEmpty(t *testing.T) {
	t.Run("python", func(t *testing.T) {
		target, err := GetPythonArchTarget()
		if err != nil {
			t.Fatal(err)
		}
		switch runtime.GOOS {
		case "windows":
			if target != "x86_64-pc-windows-msvc" {
				t.Errorf("windows target = %q", target)
			}
		case "linux":
			switch runtime.GOARCH {
			case "amd64":
				if target != "x86_64-unknown-linux-gnu" {
					t.Errorf("linux/amd64 target = %q", target)
				}
			case "arm64":
				if target != "aarch64-unknown-linux-gnu" {
					t.Errorf("linux/arm64 target = %q", target)
				}
			}
		case "darwin":
			if target == "" {
				t.Error("darwin target is empty")
			}
		}
	})

	t.Run("nodejs", func(t *testing.T) {
		os, arch, err := GetNodejsOsArch()
		if err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS == "windows" && os != "win" {
			t.Errorf("windows os = %q", os)
		}
		if runtime.GOARCH == "amd64" && arch != "x64" {
			t.Errorf("amd64 arch = %q", arch)
		}
	})

	t.Run("uv", func(t *testing.T) {
		archive, err := GetUvArchiveName()
		if err != nil {
			t.Fatal(err)
		}
		if archive == "" {
			t.Error("uv archive name is empty")
		}
	})
}
