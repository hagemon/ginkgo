//go:build windows

package ftpapp

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

// hideCommandWindow prevents Windows GUI apps from flashing a console window
// when running background helper commands like wsl.exe or powershell.exe.
func hideCommandWindow(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= createNoWindow
}
