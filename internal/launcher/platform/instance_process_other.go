//go:build !windows && !unix

package platform

import "os/exec"

// PrepareInstanceProcess is a no-op on unsupported platforms.
func PrepareInstanceProcess(*exec.Cmd) {}
