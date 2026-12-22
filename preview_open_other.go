//go:build !darwin || ios

package main

import "github.com/egoist/mygo"

// openPreviewFile opens a cached remote file with the OS default application.
func openPreviewFile(localPath, _ string) error {
	return mygo.Shell.OpenPath(localPath)
}
