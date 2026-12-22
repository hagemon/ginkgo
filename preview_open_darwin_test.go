//go:build darwin && !ios

package main

import (
	"testing"
)

func TestQuickLookFrameworkAvailableDarwin(t *testing.T) {
	if !ensureQuickLookLoaded() {
		t.Fatal("expected Quartz QLPreviewView and NSWindow classes to load on macOS")
	}
}
