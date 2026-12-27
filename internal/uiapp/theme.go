package uiapp

import (
	"fmt"
	"math"
	"runtime"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Kero-inspired adaptive light/dark color tokens.
var (
	colSidebarBG     = s.LightDark(s.Hex("#eceef4"), s.Hex("#141418"))
	colText          = s.LightDark(s.Hex("#1d1d1f"), s.Hex("#ececf0"))
	colTextMuted     = s.LightDark(s.Hex("#6e6e78"), s.Hex("#a4a4b0"))
	colTextFaint     = s.LightDark(s.Hex("#9c9ca8"), s.Hex("#757582"))
	colRowHover      = s.LightDark(s.RGBA(0, 0, 0, 0.045), s.RGBA(255, 255, 255, 0.055))
	colRowPressed    = s.LightDark(s.RGBA(0, 0, 0, 0.08), s.RGBA(255, 255, 255, 0.09))
	colRowSelected   = s.LightDark(s.Hex("#ffffff"), s.RGBA(255, 255, 255, 0.105))
	colRowSelBorder  = s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(255, 255, 255, 0.08))
	colCardBG        = s.LightDark(s.Hex("#ffffff"), s.Hex("#1c1c22"))
	colCardBorder    = s.LightDark(s.RGBA(0, 0, 0, 0.075), s.RGBA(255, 255, 255, 0.08))
	colCardShadow    = s.LightDark(s.RGBA(20, 20, 50, 0.07), s.RGBA(0, 0, 0, 0.36))
	colPaneSubtle    = s.LightDark(s.Hex("#fafbfd"), s.Hex("#19191f"))
	colControlBG     = s.LightDark(s.Hex("#ffffff"), s.RGBA(255, 255, 255, 0.055))
	colControlHover  = s.LightDark(s.Hex("#f5f7fc"), s.RGBA(255, 255, 255, 0.09))
	colControlBorder = s.LightDark(s.RGBA(0, 0, 0, 0.10), s.RGBA(255, 255, 255, 0.11))
	colDivider       = s.LightDark(s.RGBA(0, 0, 0, 0.065), s.RGBA(255, 255, 255, 0.075))
	colChipBG        = s.LightDark(s.RGBA(0, 0, 0, 0.05), s.RGBA(255, 255, 255, 0.07))
	colKbdBG         = s.LightDark(s.RGBA(0, 0, 0, 0.045), s.RGBA(255, 255, 255, 0.07))
	colKbdBorder     = s.LightDark(s.RGBA(0, 0, 0, 0.09), s.RGBA(255, 255, 255, 0.12))
	colAccent        = s.LightDark(s.Hex("#3b6cf6"), s.Hex("#5b87ff"))
	colAccentSoft    = s.LightDark(s.RGBA(59, 108, 246, 0.11), s.RGBA(91, 135, 255, 0.16))
	colAccentRing    = s.LightDark(s.RGBA(59, 108, 246, 0.34), s.RGBA(91, 135, 255, 0.42))
	colGreen         = s.LightDark(s.Hex("#22c55e"), s.Hex("#30d158"))
	colGreenGlow     = s.LightDark(s.RGBA(34, 197, 94, 0.28), s.RGBA(48, 209, 88, 0.30))
	colAmber         = s.LightDark(s.Hex("#d97706"), s.Hex("#f59e0b"))
	colDanger        = s.LightDark(s.Hex("#d93a35"), s.Hex("#f87171"))
	colDangerSoft    = s.LightDark(s.RGBA(217, 58, 53, 0.11), s.RGBA(248, 113, 113, 0.14))
	colFolderBlue    = s.LightDark(s.Hex("#4c82f7"), s.Hex("#6694ff"))
	colOverlay       = s.LightDark(s.RGBA(15, 16, 28, 0.24), s.RGBA(0, 0, 0, 0.54))
	colPopoverBG     = s.LightDark(s.Hex("#ffffff"), s.Hex("#24242c"))
	colWhite         = s.Hex("#ffffff")
	colWhiteFaint    = s.RGBA(255, 255, 255, 0.22)
	colTransparent   = s.RGBA(0, 0, 0, 0)
	colRowSelShadow  = s.LightDark(s.RGBA(20, 20, 50, 0.08), s.RGBA(0, 0, 0, 0.28))
	colModalShadow   = s.LightDark(s.RGBA(15, 18, 38, 0.18), s.RGBA(0, 0, 0, 0.55))
	colDropOverlayBG = s.LightDark(s.RGBA(59, 108, 246, 0.09), s.RGBA(91, 135, 255, 0.14))
	colLostOverlayBG = s.LightDark(s.RGBA(255, 255, 255, 0.45), s.RGBA(20, 20, 26, 0.52))
	colMonoFont      = monoFontName()
)

func monoFontName() string {
	if runtime.GOOS == "darwin" {
		return "SF Mono"
	}
	if runtime.GOOS == "windows" {
		return "Consolas"
	}
	return "monospace"
}

var (
	sidebarMotion = ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.CubicBezier(0.25, 1, 0.5, 1)}
	panelMotion   = ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.CubicBezier(0.25, 1, 0.5, 1)}
	snappyMotion  = ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.CubicBezier(0.25, 1, 0.5, 1)}
)

// Reusable style bundles.
var (
	stIconBtn = s.Of(
		s.Width(28),
		s.Height(26),
		s.Radius(6),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.TextColor(colTextMuted),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(colRowHover), s.TextColor(colText)),
		s.Pressed(s.Background(colRowPressed)),
		s.Disabled(s.Opacity(0.35), s.Cursor(s.CursorDefault)),
	)

	stIconBtnSm = s.Of(
		s.Width(22),
		s.Height(22),
		s.Radius(5),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.TextColor(colTextMuted),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(colRowHover), s.TextColor(colText)),
		s.Pressed(s.Background(colRowPressed)),
		s.Disabled(s.Opacity(0.32), s.Cursor(s.CursorDefault)),
	)

	stIconBtnDanger = s.Of(
		stIconBtnSm,
		s.Hover(s.Background(colDangerSoft), s.TextColor(colDanger)),
	)

	stKbd = s.Of(
		s.FontSize(10.5),
		s.TextColor(colTextMuted),
		s.Padding(1, 5),
		s.Radius(4),
		s.Background(colKbdBG),
		s.BorderWidth(1),
		s.BorderColor(colKbdBorder),
		s.SingleLine(true),
	)

	stPrimaryBtn = s.Of(
		s.Height(31),
		s.Padding(0, 14),
		s.Radius(7),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(6),
		s.Background(colAccent),
		s.TextColor(colWhite),
		s.FontSize(12.5),
		s.FontWeight(s.Medium),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Opacity(0.92)),
		s.Pressed(s.Opacity(0.84)),
		s.Disabled(s.Opacity(0.68), s.Cursor(s.CursorDefault)),
	)

	stSecondaryBtn = s.Of(
		s.Height(31),
		s.Padding(0, 13),
		s.Radius(7),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(6),
		s.Background(colControlBG),
		s.BorderWidth(1),
		s.BorderColor(colControlBorder),
		s.TextColor(colText),
		s.FontSize(12.5),
		s.FontWeight(s.Medium),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(colControlHover)),
		s.Pressed(s.Background(colRowPressed)),
		s.Disabled(s.Opacity(0.55), s.Cursor(s.CursorDefault)),
	)

	stFieldInput = s.Of(
		s.Height(33),
		s.Width(s.Fill),
		s.Padding(0, 10),
		s.Radius(8),
		s.Background(colControlBG),
		s.BorderWidth(1),
		s.BorderColor(colControlBorder),
		s.FontSize(12.5),
		s.TextColor(colText),
		s.Hover(s.BorderColor(colAccent)),
		s.Focused(
			s.BorderColor(colAccent),
			s.Shadow(s.BoxShadow{Spread: 2.5, Color: colAccentSoft}),
		),
	)

	stFieldLabel = s.Of(
		s.FontSize(12),
		s.FontWeight(s.Medium),
		s.TextColor(colTextMuted),
	)
)

func modKeyText() string {
	if runtime.GOOS == "darwin" {
		return "⌘"
	}
	return "Ctrl+"
}

func pathShortcutText() string {
	if runtime.GOOS == "darwin" {
		return "⌘⇧G"
	}
	return "Ctrl+Shift+G"
}

func formatBytes(n int64) string {
	if n < 0 {
		return "—"
	}
	if n == 0 {
		return "0 B"
	}
	units := []string{"B", "KB", "MB", "GB", "TB"}
	v := float64(n)
	idx := 0
	for v >= 1024 && idx < len(units)-1 {
		v /= 1024
		idx++
	}
	switch {
	case idx == 0:
		return fmt.Sprintf("%d B", n)
	case v >= 100:
		return fmt.Sprintf("%.0f %s", v, units[idx])
	case v >= 10:
		return fmt.Sprintf("%.1f %s", v, units[idx])
	default:
		return fmt.Sprintf("%.2f %s", v, units[idx])
	}
}

func formatSpeed(bps float64) string {
	if math.IsNaN(bps) || math.IsInf(bps, 0) || bps <= 0 {
		return "0 B/s"
	}
	return formatBytes(int64(bps)) + "/s"
}

func formatModTime(ms int64) string {
	if ms <= 0 {
		return "—"
	}
	t := time.UnixMilli(ms)
	if t.Year() == time.Now().Year() {
		return t.Format("01-02 15:04")
	}
	return t.Format("2006-01-02 15:04")
}

func normalizeComparableRemote(raw, homeDir string) string {
	home := strings.TrimRight(strings.ReplaceAll(strings.TrimSpace(homeDir), "\\", "/"), "/")
	if home == "" {
		home = "/"
	}
	p := strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/")
	if p == "" || p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		if home == "/" {
			p = "/" + strings.TrimPrefix(p, "~/")
		} else {
			p = home + "/" + strings.TrimPrefix(p, "~/")
		}
	}
	for strings.Contains(p, "//") {
		p = strings.ReplaceAll(p, "//", "/")
	}
	if len(p) > 1 {
		p = strings.TrimRight(p, "/")
	}
	if p == "" {
		return "/"
	}
	return p
}
