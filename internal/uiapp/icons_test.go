package uiapp

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestTightCropIconPNG(t *testing.T) {
	for _, rel := range []string{"icon-ui.png", "icon-dotmatrix-ui.png"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "assets", rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		origCfg, err := png.DecodeConfig(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("decode orig %s: %v", rel, err)
		}
		cropped := tightCropIconPNG(raw)
		cropCfg, err := png.DecodeConfig(bytes.NewReader(cropped))
		if err != nil {
			t.Fatalf("decode cropped %s: %v", rel, err)
		}
		if cropCfg.Width != cropCfg.Height {
			t.Fatalf("%s: expected square cropped icon, got %dx%d", rel, cropCfg.Width, cropCfg.Height)
		}
		if cropCfg.Width >= origCfg.Width {
			t.Fatalf("%s: expected cropped width (%d) < original (%d)", rel, cropCfg.Width, origCfg.Width)
		}
		if cropCfg.Width < 190 || cropCfg.Width > 220 {
			t.Fatalf("%s: unexpected cropped size %d (expected ~208)", rel, cropCfg.Width)
		}
	}

	// Empty and invalid input fall back safely without panicking.
	if got := tightCropIconPNG(nil); got != nil {
		t.Fatalf("expected nil for nil input, got %d bytes", len(got))
	}
	bad := []byte("not-a-png")
	if got := tightCropIconPNG(bad); !bytes.Equal(got, bad) {
		t.Fatalf("expected invalid PNG to fall back unchanged")
	}
}
