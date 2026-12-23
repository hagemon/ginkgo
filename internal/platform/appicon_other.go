//go:build !darwin || ios

package platform

// SetAppBundleIcon is a no-op on non-macOS platforms.
func SetAppBundleIcon([]byte) {}
