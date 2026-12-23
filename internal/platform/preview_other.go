//go:build !darwin || ios

package platform

import "github.com/egoist/mygo"

// OpenPreviewFile opens a cached remote file with the OS default application.
func OpenPreviewFile(localPath, _ string) error {
	return mygo.Shell.OpenPath(localPath)
}
