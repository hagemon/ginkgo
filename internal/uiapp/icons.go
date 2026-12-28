package uiapp

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"math"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	logoBitmapOnce           sync.Once
	logoBitmap               *ui.Bitmap
	logoDotMatrixBitmapOnce  sync.Once
	logoDotMatrixBitmap      *ui.Bitmap
	logoPreviewDefaultOnce   sync.Once
	logoPreviewDefault       *ui.Bitmap
	logoPreviewDotMatrixOnce sync.Once
	logoPreviewDotMatrix     *ui.Bitmap
	logoTightDefaultOnce     sync.Once
	logoTightDefaultPNG      []byte
	logoTightDotMatrixOnce   sync.Once
	logoTightDotMatrixPNG    []byte

	icSidebar        = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect width="18" height="18" x="3" y="3" rx="2"/><path d="M9 3v18"/></svg>`)
	icPlus           = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h14"/><path d="M12 5v14"/></svg>`)
	icChevRight      = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m9 18 6-6-6-6"/></svg>`)
	icChevDown       = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg>`)
	icChevUp         = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m18 15-6-6-6 6"/></svg>`)
	icChevronsUpDown = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m7 15 5 5 5-5"/><path d="m7 9 5-5 5 5"/></svg>`)
	icFolder         = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/></svg>`)
	icFolderOpen     = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m6 14 1.5-2.9A2 2 0 0 1 9.24 10H20a2 2 0 0 1 1.94 2.5l-1.54 6a2 2 0 0 1-1.95 1.5H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.69.9l.81 1.2a2 2 0 0 0 1.67.9H18a2 2 0 0 1 2 2v2"/></svg>`)
	icFile           = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/></svg>`)
	icUp             = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><polyline points="9 14 4 9 9 4"/><path d="M20 20v-7a4 4 0 0 0-4-4H4"/></svg>`)
	icRefresh        = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16"/><path d="M8 16H3v5"/></svg>`)
	icHome           = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m3 9 9-7 9 7v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/><polyline points="9 22 9 12 15 12 15 22"/></svg>`)
	icStar           = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/></svg>`)
	icEye            = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M2.062 12.348a1 1 0 0 1 0-.696 10.75 10.75 0 0 1 19.876 0 1 1 0 0 1 0 .696 10.75 10.75 0 0 1-19.876 0"/><circle cx="12" cy="12" r="3"/></svg>`)
	icEyeOff         = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M10.733 5.076a10.744 10.744 0 0 1 11.205 6.575 1 1 0 0 1 0 .696 10.747 10.747 0 0 1-1.444 2.49"/><path d="M14.084 14.158a3 3 0 0 1-4.242-4.242"/><path d="M17.479 17.499a10.75 10.75 0 0 1-15.417-5.151 1 1 0 0 1 0-.696 10.75 10.75 0 0 1 4.446-5.143"/><path d="m2 2 20 20"/></svg>`)
	icSettings       = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/></svg>`)
	icPalette        = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="13.5" cy="6.5" r=".5" fill="currentColor"/><circle cx="17.5" cy="10.5" r=".5" fill="currentColor"/><circle cx="8.5" cy="7.5" r=".5" fill="currentColor"/><circle cx="6.5" cy="12.5" r=".5" fill="currentColor"/><path d="M12 2C6.5 2 2 6.5 2 12s4.5 10 10 10c.926 0 1.648-.746 1.648-1.688 0-.437-.18-.835-.437-1.125-.29-.289-.438-.652-.438-1.125a1.64 1.64 0 0 1 1.668-1.668h1.996c3.051 0 5.555-2.503 5.555-5.554C21.965 6.012 17.461 2 12 2z"/></svg>`)
	icTerminal       = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><polyline points="4 17 10 11 4 5"/><line x1="12" x2="20" y1="19" y2="19"/></svg>`)
	icBookmark       = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m19 21-7-4-7 4V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2Z"/><line x1="12" x2="12" y1="7" y2="13"/><line x1="9" x2="15" y1="10" y2="10"/></svg>`)
	icUnplug         = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m19 5 3-3"/><path d="m2 22 3-3"/><path d="M6.3 20.3a2.4 2.4 0 0 0 3.4 0L12 18l-6-6-2.3 2.3a2.4 2.4 0 0 0 0 3.4Z"/><path d="M7.5 13.5 10 11"/><path d="M10.5 16.5 13 14"/><path d="m12 6 6 6 2.3-2.3a2.4 2.4 0 0 0 0-3.4l-2.6-2.6a2.4 2.4 0 0 0-3.4 0Z"/></svg>`)
	icTrash          = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18"/><path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6"/><path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"/></svg>`)
	icMore           = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/><circle cx="5" cy="12" r="1"/></svg>`)
	icClose          = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>`)
	icWinMin         = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M5 12h14"/></svg>`)
	icWinMax         = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><rect width="14" height="14" x="5" y="5" rx="2"/></svg>`)
	icWinRestore     = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><rect width="11" height="11" x="4" y="9" rx="1.5"/><path d="M8 9V6.5A1.5 1.5 0 0 1 9.5 5h8A1.5 1.5 0 0 1 19 6.5v8a1.5 1.5 0 0 1-1.5 1.5H15"/></svg>`)
	icUpload         = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m18 9-6-6-6 6"/><path d="M12 3v14"/><path d="M5 21h14"/></svg>`)
	icDownload       = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 17V3"/><path d="m6 11 6 6 6-6"/><path d="M19 21H5"/></svg>`)
	icServer         = mustIcon(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect width="20" height="8" x="2" y="2" rx="2" ry="2"/><rect width="20" height="8" x="2" y="14" rx="2" ry="2"/><line x1="6" x2="6.01" y1="6" y2="6"/><line x1="6" x2="6.01" y1="18" y2="18"/></svg>`)
)

func getLogoBitmap() *ui.Bitmap {
	if len(logoPNG) == 0 {
		return nil
	}
	logoBitmapOnce.Do(func() {
		if bmp, err := ui.DecodeBitmapScaled(logoPNG, 64); err == nil {
			logoBitmap = bmp
		}
	})
	return logoBitmap
}

func getLogoDotMatrixBitmap() *ui.Bitmap {
	if len(logoDotMatrixPNG) == 0 {
		return nil
	}
	logoDotMatrixBitmapOnce.Do(func() {
		if bmp, err := ui.DecodeBitmapScaled(logoDotMatrixPNG, 64); err == nil {
			logoDotMatrixBitmap = bmp
		}
	})
	return logoDotMatrixBitmap
}

func getLogoPreviewDefault() *ui.Bitmap {
	if len(logoPNG) == 0 {
		return nil
	}
	logoPreviewDefaultOnce.Do(func() {
		if bmp, err := ui.DecodeBitmapScaled(logoPNG, 128); err == nil {
			logoPreviewDefault = bmp
		}
	})
	return logoPreviewDefault
}

func getLogoPreviewDotMatrix() *ui.Bitmap {
	if len(logoDotMatrixPNG) == 0 {
		return nil
	}
	logoPreviewDotMatrixOnce.Do(func() {
		if bmp, err := ui.DecodeBitmapScaled(logoDotMatrixPNG, 128); err == nil {
			logoPreviewDotMatrix = bmp
		}
	})
	return logoPreviewDotMatrix
}

// getTightLogoPNG returns a square PNG with the outer transparent macOS icon-grid
// padding trimmed away so Windows taskbar and system tray icons fill their slots
// at full native visual size instead of looking ~20% smaller.
func getTightLogoPNG(name string) []byte {
	if name == "dotmatrix" && len(logoDotMatrixPNG) > 0 {
		logoTightDotMatrixOnce.Do(func() {
			logoTightDotMatrixPNG = tightCropIconPNG(logoDotMatrixPNG)
		})
		return logoTightDotMatrixPNG
	}
	if len(logoPNG) == 0 {
		return nil
	}
	logoTightDefaultOnce.Do(func() {
		logoTightDefaultPNG = tightCropIconPNG(logoPNG)
	})
	return logoTightDefaultPNG
}

func tightCropIconPNG(raw []byte) []byte {
	if len(raw) == 0 {
		return raw
	}
	src, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return raw
	}
	b := src.Bounds()
	minX, minY := b.Max.X, b.Max.Y
	maxX, maxY := b.Min.X, b.Min.Y
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			_, _, _, a := src.At(x, y).RGBA()
			// Ignore faint drop-shadow pixels outside the icon squircle.
			if a>>8 > 32 {
				if x < minX {
					minX = x
				}
				if y < minY {
					minY = y
				}
				if x+1 > maxX {
					maxX = x + 1
				}
				if y+1 > maxY {
					maxY = y + 1
				}
			}
		}
	}
	if minX >= maxX || minY >= maxY {
		return raw
	}
	w, h := maxX-minX, maxY-minY
	side := max(w, h) + 2 // 1px anti-aliasing margin on each side
	if side >= b.Dx() && side >= b.Dy() {
		return raw
	}
	dst := image.NewNRGBA(image.Rect(0, 0, side, side))
	offX := (side - w) / 2
	offY := (side - h) / 2
	draw.Draw(dst, image.Rect(offX, offY, offX+w, offY+h), src, image.Pt(minX, minY), draw.Src)
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return raw
	}
	return out.Bytes()
}

func mustIcon(svg string) *ui.SVG {
	return ui.MustParseSVG([]byte(svg))
}

// pixelSpinner renders a crisp retro 3x3 pixel-art chase loader in the app's
// theme accent color. Reusable at any pixel size (e.g. 3px in sidebar, 3.5px in buttons, 7px in panes).
func pixelSpinner(px float32) {
	pixelSpinnerColored(px, colAccent, colChipBG)
}

// pixelSpinnerOnAccent renders the retro 3x3 pixel-art chase loader in white
// for high-contrast visibility inside accent-colored primary buttons.
func pixelSpinnerOnAccent(px float32) {
	pixelSpinnerColored(px, colWhite, colWhiteFaint)
}

func pixelSpinnerColored(px float32, activeCol, idleCol s.Color) {
	gap := max(float32(1), float32(math.Round(float64(px*0.28))))
	phase := ui.Loop(680*time.Millisecond, ui.Linear)

	// Clockwise perimeter order around a 3x3 pixel grid; -1 is the hollow center cell.
	order := [3][3]int{
		{0, 1, 2},
		{7, -1, 3},
		{6, 5, 4},
	}

	ui.Column().Style(s.Gap(gap), s.Shrink(0)).Children(func() {
		for r := 0; r < 3; r++ {
			rowIdx := r
			ui.Row().Style(s.Gap(gap)).Children(func() {
				for c := 0; c < 3; c++ {
					slot := order[rowIdx][c]
					if slot < 0 {
						ui.Box().Style(s.Size(s.Px(px), s.Px(px)))
						continue
					}
					idx := slot
					ui.Box().Style(
						s.Size(s.Px(px), s.Px(px)),
						s.Radius(1),
						s.Dynamic(func() s.Attr {
							head := int(math.Floor(float64(phase.Get()*8))) % 8
							dist := (head - idx + 8) % 8
							switch dist {
							case 0:
								return s.Of(s.Background(activeCol), s.Opacity(1))
							case 1:
								return s.Of(s.Background(activeCol), s.Opacity(0.76))
							case 2:
								return s.Of(s.Background(activeCol), s.Opacity(0.46))
							case 3:
								return s.Of(s.Background(activeCol), s.Opacity(0.24))
							default:
								return s.Of(s.Background(idleCol), s.Opacity(1))
							}
						}),
					)
				}
			})
		}
	})
}
