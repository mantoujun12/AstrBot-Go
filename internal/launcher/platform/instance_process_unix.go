//go:build unix

package platform

import (
	"os/exec"
	"syscall"
)

// PrepareInstanceProcess starts a hosted instance in its own process group.
func PrepareInstanceProcess(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
}
