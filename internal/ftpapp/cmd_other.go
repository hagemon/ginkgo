//go:build !windows

package ftpapp

import "os/exec"

func hideCommandWindow(*exec.Cmd) {}
