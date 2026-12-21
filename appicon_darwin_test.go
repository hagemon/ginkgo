//go:build darwin && !ios

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetAppBundleIconDarwin(t *testing.T) {
	dir := t.TempDir()
	bundle := filepath.Join(dir, "GinkgoTest.app")
	if err := os.MkdirAll(bundle, 0o755); err != nil {
		t.Fatal(err)
	}

	if ok := setAppBundleIconAt(bundle, logoDotMatrixPNG); !ok {
		t.Fatal("expected NSWorkspace setIcon:forFile:options: to succeed")
	}
	iconFile := filepath.Join(bundle, "Icon\r")
	if _, err := os.Stat(iconFile); err != nil {
		t.Fatalf("expected custom Icon\\r file to be created on bundle, err=%v", err)
	}

	if ok := setAppBundleIconAt(bundle, nil); !ok {
		t.Fatal("expected clearing custom icon to succeed")
	}
	if _, err := os.Stat(iconFile); !os.IsNotExist(err) {
		t.Fatalf("expected custom Icon\\r file to be removed when restored to default, err=%v", err)
	}
}
