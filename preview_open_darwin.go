//go:build darwin && !ios

package main

import (
	"os/exec"

	"github.com/egoist/mygo"
)

// openPreviewFile opens a cached remote file with macOS Quick Look (`qlmanage -p`),
// falling back to the system default application if Quick Look cannot be launched.
func openPreviewFile(localPath string) error {
	cmd := exec.Command("qlmanage", "-p", localPath)
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err == nil {
		go func() { _ = cmd.Wait() }()
		return nil
	}
	return mygo.Shell.OpenPath(localPath)
}
