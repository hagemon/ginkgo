package uiapp

import (
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"ginkgo/internal/ftpapp"
)

// Assets holds build-time embedded resources injected from the root package.
type Assets struct {
	Version          string
	LogoPNG          []byte
	LogoDotMatrixPNG []byte
}

var (
	appVersion       = "0.1.0"
	logoPNG          []byte
	logoDotMatrixPNG []byte
)

func applyAssets(assets Assets) {
	if v := strings.TrimPrefix(strings.TrimSpace(assets.Version), "v"); v != "" {
		appVersion = v
	}
	if len(assets.LogoPNG) > 0 {
		logoPNG = assets.LogoPNG
	}
	if len(assets.LogoDotMatrixPNG) > 0 {
		logoDotMatrixPNG = assets.LogoDotMatrixPNG
	}
}

// Kero-aligned chrome geometry: traffic lights, sidebar topbar, and card header
// all share the exact same vertical centerline (barMid = 30).
const (
	barMid  = 30
	topBar  = 2 * barMid             // 60: centered on y = 30
	cardGap = 8                      // card top/bottom/right margin
	headerH = 2 * (barMid - cardGap) // 44: card starts at y = 8, centered on 8 + 22 = 30
)

func leadX(tb ui.TitleBar) float32 {
	if runtime.GOOS == "darwin" {
		if tb.Left > 0 {
			return tb.Left + cardGap
		}
		return 84
	}
	return 2 * cardGap
}

func (a *appModel) view() {
	c := ui.Current()
	a.attachContext(c)
	bar := c.TitleBar()

	// Global keyboard shortcuts: Cmd/Ctrl+B, Cmd/Ctrl+Shift+G, and dual-pane Cmd/Ctrl+C/X/V.
	ui.Shortcut(ui.Cmd, ui.KeyB, a.toggleSidebar)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyG, a.focusPathBar)
	ui.Shortcut(ui.Cmd, ui.KeyC, a.shortcutCopy)
	ui.Shortcut(ui.Cmd, ui.KeyX, a.shortcutCut)
	ui.Shortcut(ui.Cmd, ui.KeyV, a.shortcutPaste)

	progress := ui.AnimateTo(func() float32 {
		if a.sidebarHidden.Get() {
			return 0
		}
		return 1
	}, sidebarMotion)

	// Quantize chrome layout to whole pixels just like Kero so traffic lights,
	// revealed sidebar buttons, and the header title move together without jitter.
	type chromeMetrics struct {
		shown       float32
		sideW       float32
		mainPad     float32
		buttonsLeft float32
		headerPad   float32
	}
	chrome := ui.NewMemo(func() chromeMetrics {
		width := a.sidebarWidth.Get()
		p := min(max(progress.Get(), 0), 1)
		sideW := float32(math.Round(float64(width * p)))
		shown := sideW / width
		mainPad := float32(math.Round(float64(cardGap * (1 - shown))))
		tb := bar.Get()
		lead := leadX(tb)
		buttonsLeft := lead - (sideW + mainPad)
		hiddenX := lead + 68 // room for show-sidebar + add-machine buttons + gap
		shownX := width + 14
		titleX := float32(math.Round(float64(hiddenX + (shownX-hiddenX)*shown)))
		return chromeMetrics{
			shown:       shown,
			sideW:       sideW,
			mainPad:     mainPad,
			buttonsLeft: buttonsLeft,
			headerPad:   titleX - sideW - mainPad,
		}
	})

	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(colSidebarBG),
		s.Align(s.Stretch),
		s.Overflow(s.Clip),
	).Children(func() {
		a.sidebarView(progress)

		// Main right stage holding Kero-style floating rounded card.
		ui.Column().Style(
			s.Grow(1),
			s.MinWidth(0),
			s.Height(s.Fill),
			s.Dynamic(func() s.Attr {
				return s.Padding(cardGap, cardGap, cardGap, chrome.Get().mainPad)
			}),
		).Children(func() {
			ui.Column().Style(
				s.Grow(1),
				s.MinHeight(0),
				s.Width(s.Fill),
				s.Radius(12),
				s.Background(colCardBG),
				s.BorderWidth(1),
				s.BorderColor(colCardBorder),
				s.Shadow(s.BoxShadow{Y: 2, Blur: 14, Color: colCardShadow}),
				s.Overflow(s.Clip),
			).Children(func() {
				// Kero-aligned card header: vertical center = cardGap + headerH/2 = barMid (30),
				// matching macOS traffic lights whether sidebar is open or collapsed!
				ui.Row().DragWindow().Style(
					s.Width(s.Fill),
					s.Height(headerH),
					s.Shrink(0),
					s.Align(s.Center),
					s.Gap(8),
					s.Position(s.Relative),
					s.BorderWidth(0, 0, 1, 0),
					s.BorderColor(colDivider),
					s.Dynamic(func() s.Attr {
						right := float32(12)
						if runtime.GOOS != "darwin" {
							right = 8
						}
						return s.Padding(0, right, 0, chrome.Get().headerPad)
					}),
				).Children(func() {
					// When sidebar hides, reveal sidebar toggle + add machine buttons right after
					// macOS traffic lights on the exact same horizontal & vertical alignment as Kero.
					ui.Show(func() bool { return chrome.Get().shown < 0.5 }, func() {
						ui.Row().Style(
							s.Position(s.Absolute),
							s.Top(0),
							s.Bottom(0),
							s.Align(s.Center),
							s.Gap(2),
							s.Left(func() s.Length { return s.Offset(chrome.Get().buttonsLeft) }),
							s.Opacity(func() float32 { return max(0, 1-2*chrome.Get().shown) }),
						).Children(func() {
							iconButton(icSidebar, 16, a.trFn("sidebar.show"), stIconBtn, a.toggleSidebar)
							iconButton(icPlus, 16, a.trFn("sidebar.addMachine"), stIconBtn, a.openAddMachineModal)
						})
					})

					ui.Show(
						func() bool { return a.appIcon.Get() == "dotmatrix" },
						func() {
							if bmp := getLogoDotMatrixBitmap(); bmp != nil {
								ui.Image(bmp).Style(s.Size(20, 20), s.Shrink(0))
							}
						},
						func() {
							if bmp := getLogoBitmap(); bmp != nil {
								ui.Image(bmp).Style(s.Size(20, 20), s.Shrink(0))
							}
						},
					)
					ui.Text("Ginkgo").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colText), s.Shrink(0))

					ui.Show(func() bool { _, ok := a.activeMachine(); return ok }, func() {
						ui.Text(func() string {
							if m, ok := a.activeMachine(); ok {
								return fmt.Sprintf("/ %s (%s:%d)", m.Alias, m.Host, m.Port)
							}
							return ""
						}).Style(
							s.FontSize(11.5),
							s.Font(colMonoFont),
							s.TextColor(colTextMuted),
							s.SingleLine(true),
							s.MinWidth(0),
							s.Shrink(1),
						)
					})

					// Kero-style compact window controls for Windows & Linux (aligned inside card header).
					if runtime.GOOS != "darwin" {
						ui.Spacer()
						ui.Row().Style(s.Align(s.Center), s.Gap(2), s.Shrink(0)).Children(func() {
							winCtrlBtn := s.Of(
								s.Width(26),
								s.Height(24),
								s.Radius(6),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.TextColor(colTextMuted),
								s.Cursor(s.CursorPointer),
								s.Hover(s.Background(colRowHover), s.TextColor(colText)),
								s.Pressed(s.Background(colRowPressed)),
							)
							winCloseBtn := s.Of(
								s.Width(26),
								s.Height(24),
								s.Radius(6),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.TextColor(colTextMuted),
								s.Cursor(s.CursorPointer),
								s.Hover(s.Background(colDanger), s.TextColor(colWhite)),
								s.Pressed(s.Background(colDanger), s.TextColor(colWhite), s.Opacity(0.88)),
							)
							iconButton(icWinMin, 12, a.trFn("win.minimize"), winCtrlBtn, func() {
								a.mu.Lock()
								w := a.win
								a.mu.Unlock()
								if w != nil {
									w.Minimize()
								}
							})
							ui.ButtonBase().Style(winCtrlBtn).
								Label(func() string {
									if a.winMaximized.Get() {
										return a.tr("win.restore")
									}
									return a.tr("win.maximize")
								}).
								OnClick(func() {
									a.mu.Lock()
									w := a.win
									a.mu.Unlock()
									if w != nil {
										w.ToggleMaximize()
									}
								}).
								Children(func() {
									ui.Show(
										a.winMaximized,
										func() { ui.Icon(icWinRestore).Style(s.Size(11, 11)) },
										func() { ui.Icon(icWinMax).Style(s.Size(11, 11)) },
									)
								})
							iconButton(icClose, 12, a.trFn("common.close"), winCloseBtn, func() {
								a.mu.Lock()
								w := a.win
								a.mu.Unlock()
								if w != nil {
									w.Close()
								}
							})
						})
					}
				})

				// Dual-pane file browser.
				a.dualPaneView()

				// Bottom collapsible transfer drawer (pushes dual-pane up when active).
				a.transferPanelView()
			})
		})
	})

	// Center toasts across the entire window, lifted slightly above the bottom edge.
	ui.ToastViewport(func(v ui.Element) {
		v.Style(
			s.Position(s.Absolute),
			s.Left(0),
			s.Right(0),
			s.Bottom(48),
			s.Align(s.Center),
		)
	})

	a.modalsView()
}

// Run launches the native MyGo Ginkgo desktop application.
func Run(assets Assets, initialCLI ftpapp.CLIOpenTarget, refreshCLI bool) {
	applyAssets(assets)

	// Keep resident heap tighter for a lightweight desktop utility.
	debug.SetGCPercent(50)

	configDir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil || configDir == "" {
		home, _ := os.UserHomeDir()
		configDir = filepath.Join(home, ".ginkgo")
	}

	var app *appModel
	svc, err := ftpapp.NewService(ftpapp.ServiceOptions{
		ConfigDir: configDir,
		OnConnection: func(state ftpapp.ConnectionState) {
			if app != nil {
				app.onConnectionEvent(state)
			}
		},
		OnTransfer: func(task ftpapp.TransferTask) {
			if app != nil {
				app.onTransferEvent(task)
			}
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	defer svc.Close()

	app = newAppModel(svc)

	ipcSrv, _ := ftpapp.StartIPCServer(configDir, func(target ftpapp.CLIOpenTarget) {
		app.applyCLIOpenTarget(target)
	})
	defer ipcSrv.Close()

	mygo.App.WhenReady(func() {
		switch app.themeMode.Peek() {
		case "dark":
			mygo.Theme.SetSource(mygo.ThemeDark)
		case "light":
			mygo.Theme.SetSource(mygo.ThemeLight)
		default:
			mygo.Theme.SetSource(mygo.ThemeSystem)
		}
		opts := mygo.WindowOptions{
			Title:             "Ginkgo",
			Width:             1180,
			Height:            760,
			MinWidth:          780,
			MinHeight:         480,
			TitleBarStyle:     mygo.TitleBarHidden,
			TitleBarHeight:    headerH,
			HideWindowButtons: runtime.GOOS != "darwin",
			BackgroundColor:   "light-dark(#eceef4, #141418)",
			StateKey:          "main",
			Content:           ui.View(app.view),
		}
		if runtime.GOOS == "darwin" {
			opts.TitleBarStyle = mygo.TitleBarHiddenInset
			opts.TitleBarHeight = topBar
			opts.TrafficLightPosition = &mygo.Point{X: 18, Y: barMid - 7}
		}
		win := mygo.NewWindow(opts)
		app.attachWindow(win)
		win.OnClose(func(e *mygo.CloseEvent) {
			if e.Quitting {
				return
			}
			if app.closeAction.Peek() == "tray" {
				e.PreventDefault()
				app.syncTray()
				win.Hide()
			}
		})
		mygo.App.OnActivate(func(hasVisibleWindows bool) {
			if !hasVisibleWindows {
				app.showMainWindow()
			}
		})
		mygo.App.OnQuit(func() {
			app.destroyTray()
		})
		app.syncTray()
		if runtime.GOOS != "darwin" {
			app.winMaximized.Set(win.IsMaximized())
			win.OnMaximize(func() { app.post(func() { app.winMaximized.Set(true) }) })
			win.OnUnmaximize(func() { app.post(func() { app.winMaximized.Set(false) }) })
			win.OnRestore(func() { app.post(func() { app.winMaximized.Set(win.IsMaximized()) }) })
		}
		if iconName := app.appIcon.Peek(); iconName != "default" || runtime.GOOS == "windows" {
			app.applySystemAppIcon(iconName, false)
		}
		if initialCLI.LocalPath != "" || initialCLI.MachineID != "" {
			app.applyCLIOpenTarget(initialCLI)
		}
		if refreshCLI {
			go svc.RefreshInstalledCLI()
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
