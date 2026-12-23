package ftpapp

import "strings"

// IsHiddenFileName reports whether a file or directory name should be treated
// as hidden when "show hidden files" is turned off. Covers Unix dotfiles,
// Office lock/owner files (`~$...`), temp files (`~XXXX.tmp`, `*.~`),
// LibreOffice lock files, and common OS metadata files.
func IsHiddenFileName(name string) bool {
	if name == "" {
		return false
	}
	if strings.HasPrefix(name, ".") {
		return true
	}
	if strings.HasPrefix(name, "~$") {
		return true
	}
	lower := strings.ToLower(name)
	if strings.HasPrefix(lower, "~") && strings.HasSuffix(lower, ".tmp") {
		return true
	}
	if strings.HasSuffix(name, "~") {
		return true
	}
	switch lower {
	case "thumbs.db", "desktop.ini", "$recycle.bin", "icon\r":
		return true
	}
	return false
}
