//go:build darwin && !ios

package platform

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func testIconPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{R: 0xE5, G: 0xA8, B: 0x23, A: 0xFF})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestSetAppBundleIconDarwin(t *testing.T) {
	dir := t.TempDir()
	bundle := filepath.Join(dir, "GinkgoTest.app")
	if err := os.MkdirAll(bundle, 0o755); err != nil {
		t.Fatal(err)
	}

	if ok := setAppBundleIconAt(bundle, testIconPNG(t)); !ok {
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
