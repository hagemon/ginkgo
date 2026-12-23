//go:build windows

package platform

import (
	"os"
	"syscall"
)

var (
	modKernel32       = syscall.NewLazyDLL("kernel32.dll")
	procAttachConsole = modKernel32.NewProc("AttachConsole")
)

const attachParentProcess = ^uintptr(0) // (DWORD)-1

// AttachParentConsole re-attaches a Windows GUI-subsystem binary to its calling
// PowerShell/CMD/WSL console when invoked in --cli mode so errors print visibly.
func AttachParentConsole() {
	r, _, _ := procAttachConsole.Call(attachParentProcess)
	if r == 0 {
		return
	}
	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout = f
		os.Stderr = f
	}
}
