//go:build windows

package platform

import (
	"os/exec"
	"syscall"
)

// PrepareInstanceProcess puts a hosted instance in its own process group and
// suppresses its console window.
func PrepareInstanceProcess(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= 0x08000000 | 0x00000200
}
