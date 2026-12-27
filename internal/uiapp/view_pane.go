package uiapp

import (
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"ginkgo/internal/ftpapp"
)

func (a *appModel) dualPaneView() {
	var dualEl ui.Element
	draggingSplit := ui.NewSignal(false)
	splitCentered := ui.NewSignal(false)

	ui.Row().Ref(&dualEl).Style(
		s.Grow(1),
		s.MinHeight(0),
		s.Width(s.Fill),
		s.Overflow(s.Clip),
	).Children(func() {
		a.filePaneView(a.local)

		// Center draggable splitter with 50/50 equal-width magnetic snap & accent highlight.
		ui.Box().Style(
			s.Width(6),
			s.Shrink(0),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Cursor(s.CursorResizeEW),
			s.Dynamic(func() s.Attr {
				if draggingSplit.Get() && splitCentered.Get() {
					return s.Background(colAccentSoft)
				}
				return s.Hover(s.Background(colAccentSoft))
			}),
		).OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button != 0 {
					return
				}
				if ev.Clicks >= 2 {
					a.splitRatio.Set(0.5)
					draggingSplit.Set(false)
					splitCentered.Set(false)
					return
				}
				draggingSplit.Set(true)
				splitCentered.Set(math.Abs(float64(a.splitRatio.Peek()-0.5)) < 0.012)
			case ui.PointerMove:
				if draggingSplit.Peek() && dualEl.Valid() {
					b := dualEl.Bounds()
					if b.W > 0 {
						ratio := min(max((ev.Window.X-b.X)/b.W, 0.28), 0.72)
						if math.Abs(float64(ratio-0.5)) < 0.012 {
							ratio = 0.5
							splitCentered.Set(true)
						} else {
							splitCentered.Set(false)
						}
						a.splitRatio.Set(ratio)
					}
				}
			case ui.PointerRelease, ui.PointerCancel:
				draggingSplit.Set(false)
				splitCentered.Set(false)
			}
		}).Children(func() {
			ui.Box().Style(
				s.Height(s.Fill),
				s.Dynamic(func() s.Attr {
					if draggingSplit.Get() && splitCentered.Get() {
						return s.Of(s.Width(2), s.Background(colAccent))
					}
					return s.Of(s.Width(1), s.Background(colDivider))
				}),
			)
		})

		a.filePaneView(a.remote)
	})
}

func (a *appModel) filePaneView(p *paneState) {
	isRemote := p.side == sideRemote
	disabled := ui.NewMemo(func() bool {
		if !isRemote {
			return false
		}
		return !a.remoteConnected()
	})

	sortedMemo := ui.NewMemoFunc(func() []ftpapp.FileEntry {
		return p.sortedEntries()
	}, func(x, y []ftpapp.FileEntry) bool {
		return slices.Equal(x, y)
	})

	active := ui.NewMemo(func() bool { return a.activePane.Get() == p.side })
	isAtDefaultLocal := ui.NewMemo(func() bool {
		if isRemote {
			return false
		}
		lp := a.local.path.Get()
		def := a.defaultLocalDir.Get()
		return lp != "" && def != "" && lp == def
	})

	remoteConnStatus := ui.NewMemo(func() ftpapp.ConnectionStatus {
		sid := a.activeSessionID.Get()
		if sid == "" {
			return ftpapp.StatusDisconnected
		}
		if st, ok := a.connections.Get()[sid]; ok {
			return st.Status
		}
		return ftpapp.StatusDisconnected
	})

	var (
		isRemoteLost         *ui.Memo[bool]
		isRemoteReconnecting *ui.Memo[bool]
		showReconnectOverlay *ui.Memo[bool]
		lostTargetPath       *ui.Memo[string]
		showEmptyState       *ui.Memo[bool] = disabled
	)
	if isRemote {
		isRemoteLost = ui.NewMemo(func() bool {
			return a.activeSessionID.Get() != "" && remoteConnStatus.Get() == ftpapp.StatusLost
		})
		isRemoteReconnecting = ui.NewMemo(func() bool {
			sid := a.activeSessionID.Get()
			return sid != "" && remoteConnStatus.Get() == ftpapp.StatusConnecting && a.remoteLoadedSession.Get() == sid
		})
		showReconnectOverlay = ui.NewMemo(func() bool {
			return isRemoteLost.Get() || isRemoteReconnecting.Get()
		})
		showEmptyState = ui.NewMemo(func() bool {
			if a.remoteConnected() {
				return false
			}
			sid := a.activeSessionID.Get()
			if showReconnectOverlay.Get() && sid != "" && a.remoteLoadedSession.Get() == sid {
				return false
			}
			return true
		})
		lostTargetPath = ui.NewMemo(func() string {
			sid := a.activeSessionID.Get()
			if sid == "" {
				return ""
			}
			if a.remoteLoadedSession.Get() == sid {
				if cur := a.remote.path.Get(); cur != "" {
					return cur
				}
			}
			if st, ok := a.connections.Get()[sid]; ok && st.CurrentPath != "" {
				return st.CurrentPath
			}
			return ""
		})
	}

	navigate := func(target string) {
		p.clearCompletions()
		target = strings.TrimSpace(target)
		if target == "" {
			p.draftPath.Set(p.path.Peek())
			return
		}
		if isRemote {
			if sid := a.activeSessionID.Peek(); sid != "" {
				a.loadRemote(sid, target)
			}
		} else {
			a.loadLocal(target)
		}
	}

	refresh := func() {
		if cur := p.path.Peek(); cur != "" {
			navigate(cur)
		}
	}

	handleDrop := func(d fileDrag, targetDir string) {
		if len(d.Paths) == 0 {
			return
		}
		if targetDir == "" {
			targetDir = p.path.Peek()
		}
		if d.Side == p.side {
			a.moveDraggedEntries(p.side, d.Paths, targetDir)
			return
		}
		if isRemote {
			a.startUpload(d.Paths, targetDir)
		} else {
			a.startDownload(d.Paths, targetDir)
		}
	}

	paneBox := ui.Column().Style(
		s.Height(s.Fill),
		s.MinWidth(0),
		s.Position(s.Relative),
		s.Overflow(s.Clip),
		s.Grow(func() float32 {
			r := a.splitRatio.Get()
			if isRemote {
				return 1 - r
			}
			return r
		}),
		s.Basis(0),
		s.Background(func() s.Color {
			if active.Get() {
				return colCardBG
			}
			return colPaneSubtle
		}),
	).
		OnHover(func(in bool) {
			if in {
				a.hoveredPane = p.side
			} else if a.hoveredPane == p.side {
				a.hoveredPane = ""
			}
		}).
		OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress {
				a.activePane.Set(p.side)
			}
		}).
		OnDragOver(func(d fileDrag, over bool) {
			if d.Side == p.side || disabled.Peek() {
				p.dropOver.Set(false)
				return
			}
			p.dropOver.Set(over)
			if !over {
				p.folderDrop.Set("")
			}
		}).
		OnDrop(func(d fileDrag, _ ui.Point) {
			p.dropOver.Set(false)
			p.folderDrop.Set("")
			if !disabled.Peek() {
				handleDrop(d, p.path.Peek())
			}
		})

	if isRemote {
		paneBox.OnFileDragOver(func(over bool) {
			if !disabled.Peek() {
				p.dropOver.Set(over)
			}
		}).OnFileDrop(func(files []string) {
			p.dropOver.Set(false)
			if !disabled.Peek() && len(files) > 0 {
				a.startUpload(files, p.path.Peek())
			}
		})
	}

	paneBox.Children(func() {
		// Content wrapper: blurred on remote connection loss while preserving the last directory view underneath.
		contentStyle := []s.Attr{
			s.Width(s.Fill),
			s.Grow(1),
			s.MinHeight(0),
		}
		if isRemote {
			contentStyle = append(contentStyle,
				s.Blur(func() float32 {
					if showReconnectOverlay.Get() {
						return 5
					}
					return 0
				}),
				s.Opacity(func() float32 {
					if showReconnectOverlay.Get() {
						return 0.72
					}
					return 1
				}),
			)
		}
		ui.Column().Style(contentStyle...).Children(func() {
			// Pane header + hover-highlighted path bar (with autocomplete popover).
			ui.Column().Style(
				s.Width(s.Fill),
				s.Shrink(0),
				s.Padding(8, 10, 8, 10),
				s.Gap(7),
				s.BorderWidth(0, 0, 1, 0),
				s.BorderColor(colDivider),
			).Children(func() {
				// Meta row: title + minimal action buttons (no redundant Back/Up button).
				ui.Row().Style(s.Width(s.Fill), s.Height(24), s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Text(func() string {
						if !isRemote {
							return a.tr("pane.local")
						}
						if m, ok := a.activeMachine(); ok {
							return m.Alias
						}
						return a.tr("pane.remote")
					}).Style(
						s.FontSize(12),
						s.FontWeight(s.Semibold),
						s.TextColor(colText),
						s.SingleLine(true),
						s.MinWidth(0),
					)

					ui.Spacer()

					ui.Row().Style(s.Align(s.Center), s.Gap(2), s.Shrink(0)).Children(func() {
						if !isRemote {
							iconButton(icHome, 13, a.trFn("pane.defaultDir"), stIconBtnSm, func() {
								if def := a.defaultLocalDir.Peek(); def != "" {
									a.loadLocal(def)
								}
							})
							ui.ButtonBase().Style(
								stIconBtnSm,
								s.Dynamic(func() s.Attr {
									if isAtDefaultLocal.Get() {
										return s.Of(s.TextColor(colAccent), s.Background(colAccentSoft))
									}
									return s.Of()
								}),
							).
								Label(a.trFn("pane.setDefault")).
								Tooltip(a.trFn("pane.setDefault")).
								OnClick(func() { a.setDefaultLocalDir(a.local.path.Peek()) }).
								Children(func() { ui.Icon(icStar).Style(s.Size(13, 13)) })

							// Open-folder icon for choosing local directory.
							iconButton(icFolderOpen, 14, a.trFn("pane.openFolder"), stIconBtnSm, a.pickLocalFolder)
						} else {
							ui.Show(func() bool { return !disabled.Get() }, func() {
								iconButton(icBookmark, 13, a.trFn("pane.bookmarkDir"), stIconBtnSm, func() {
									if m, ok := a.activeMachine(); ok {
										a.openAddFolderModal(m, a.remote.path.Peek())
									}
								})
								iconButton(icUnplug, 13, a.trFn("pane.disconnect"), stIconBtnDanger, func() {
									if sid := a.activeSessionID.Peek(); sid != "" {
										a.disconnectSession(sid)
									}
								})
							})
						}

						// Toggle hidden dotfiles (default hidden on both panes).
						ui.ButtonBase().Style(
							stIconBtnSm,
							s.Dynamic(func() s.Attr {
								if p.showHidden.Get() {
									return s.Of(s.TextColor(colAccent), s.Background(colAccentSoft))
								}
								return s.Of()
							}),
						).
							Disabled(disabled).
							Label(func() string {
								if p.showHidden.Get() {
									return a.tr("pane.hideHidden")
								}
								return a.tr("pane.showHidden")
							}).
							Tooltip(func() string {
								if p.showHidden.Get() {
									return a.tr("pane.hideHidden")
								}
								return a.tr("pane.showHidden")
							}).
							OnClick(func() { p.showHidden.Set(!p.showHidden.Peek()) }).
							Children(func() {
								ui.Show(
									p.showHidden,
									func() { ui.Icon(icEye).Style(s.Size(13, 13)) },
									func() { ui.Icon(icEyeOff).Style(s.Size(13, 13)) },
								)
							})

						ui.ButtonBase().Style(stIconBtnSm).
							Disabled(func() bool { return disabled.Get() || p.loading.Get() }).
							Label(a.trFn("pane.refresh")).
							Tooltip(a.trFn("pane.refresh")).
							OnClick(refresh).
							Children(func() { ui.Icon(icRefresh).Style(s.Size(13, 13)) })
					})
				})

				// Hover-highlighted Path Input Bar + Floating Autocomplete Popover.
				var pathBarEl ui.Element
				ui.Row().Ref(&pathBarEl).Group().Style(
					s.Width(s.Fill),
					s.Height(32),
					s.Padding(0, 8, 0, 9),
					s.Radius(8),
					s.Align(s.Center),
					s.Gap(6),
					s.BorderWidth(1),
					s.Dynamic(func() s.Attr {
						if disabled.Get() {
							return s.Of(
								s.Background(colControlBG),
								s.BorderColor(colControlBorder),
								s.Opacity(0.55),
							)
						}
						if p.editingPath.Get() {
							return s.Of(
								s.Background(colCardBG),
								s.BorderColor(colAccent),
								s.Shadow(s.BoxShadow{Spread: 2.5, Color: colAccentRing}),
							)
						}
						return s.Of(
							s.Background(colControlBG),
							s.BorderColor(colControlBorder),
							s.Hover(
								s.BorderColor(colAccent),
								s.Background(colControlHover),
								s.Shadow(s.BoxShadow{Spread: 2, Color: colAccentSoft}),
							),
						)
					}),
				).Children(func() {
					ui.Icon(icFolder).Style(
						s.Size(14, 14),
						s.Shrink(0),
						s.TextColor(func() s.Color {
							if p.editingPath.Get() {
								return colAccent
							}
							return colTextFaint
						}),
						s.GroupHover(s.TextColor(colAccent)),
					)

					in := ui.TextInputBase(p.draftPath).
						Placeholder(a.trFn("pane.pathPlaceholder")).
						ReadOnly(disabled).
						OnChange(func() {
							if !disabled.Peek() {
								a.updateCompletions(p)
							}
						}).
						OnTextKey(func(k ui.TextKey) bool {
							if disabled.Peek() {
								return false
							}
							items := p.completions.Peek()
							switch k.Key {
							case ui.KeyDown:
								if len(items) > 0 {
									next := (p.compIndex.Peek() + 1) % len(items)
									p.compIndex.Set(next)
									return true
								}
							case ui.KeyUp:
								if len(items) > 0 {
									next := p.compIndex.Peek() - 1
									if next < 0 {
										next = len(items) - 1
									}
									p.compIndex.Set(next)
									return true
								}
							case ui.KeyTab:
								if len(items) > 0 {
									idx := p.compIndex.Peek()
									if idx < 0 || idx >= len(items) {
										idx = 0
									}
									a.acceptCompletion(p, items[idx])
									return true
								}
							case ui.KeyEscape:
								if len(items) > 0 {
									p.clearCompletions()
									return true
								}
								p.draftPath.Set(p.path.Peek())
								p.editingPath.Set(false)
								return true
							}
							return false
						}).
						OnSubmit(func() {
							if !disabled.Peek() {
								navigate(p.draftPath.Peek())
							}
						})
					in.Style(
						s.Grow(1),
						s.MinWidth(0),
						s.Height(26),
						s.Font(colMonoFont),
						s.FontSize(12),
						s.TextColor(colText),
						s.Background(colTransparent),
						s.BorderWidth(0),
						s.Padding(0),
					).
						Label(func() string {
							if isRemote {
								return a.tr("pane.remotePath")
							}
							return a.tr("pane.localPath")
						}).
						OnFocus(func(focused bool) {
							p.editingPath.Set(focused)
							if focused {
								a.activePane.Set(p.side)
								if !p.suppressSelectAll {
									txt := p.draftPath.Peek()
									in.SetTextSelection(0, utf8.RuneCountInString(txt))
								}
								a.updateCompletions(p)
							} else {
								p.clearCompletions()
								p.draftPath.Set(p.path.Peek())
							}
						})
					p.pathInput = in

					ui.Show(func() bool { return !p.editingPath.Get() && !disabled.Get() }, func() {
						ui.Text(pathShortcutText()).Style(stKbd, s.Opacity(0.75), s.GroupHover(s.Opacity(1)))
					})
				})

				// Floating overlay autocomplete popover (anchored below pathBarEl, never pushes layout).
				ui.Show(func() bool { return p.editingPath.Get() && len(p.completions.Get()) > 0 }, func() {
					ui.AttachTo(pathBarEl, ui.Placement{Side: ui.SideBottom, Offset: 4, MatchWidth: true}, func(panel ui.Element) {
						panel.Style(
							s.MaxHeight(200),
							s.Padding(4),
							s.Radius(8),
							s.Background(colPopoverBG),
							s.BorderWidth(1),
							s.BorderColor(colCardBorder),
							s.Shadow(s.BoxShadow{Y: 8, Blur: 22, Color: colModalShadow}),
							s.Overflow(s.Scroll),
							s.Gap(1),
						)
						ui.For(p.completions, func(item string) string { return item }, func(item string) {
							isCur := ui.NewMemo(func() bool {
								items := p.completions.Get()
								idx := p.compIndex.Get()
								return idx >= 0 && idx < len(items) && items[idx] == item
							})
							ui.Row().Style(
								s.Width(s.Fill),
								s.Height(26),
								s.Padding(0, 8),
								s.Radius(5),
								s.Align(s.Center),
								s.Gap(6),
								s.Cursor(s.CursorPointer),
								s.Dynamic(func() s.Attr {
									if isCur.Get() {
										return s.Of(s.Background(colAccentSoft), s.TextColor(colAccent))
									}
									return s.Of(s.TextColor(colText), s.Hover(s.Background(colRowHover)))
								}),
							).OnPointer(func(ev ui.PointerEvent) {
								if ev.Kind == ui.PointerPress && ev.Button == 0 {
									a.acceptCompletion(p, item)
								}
							}).Children(func() {
								ui.Icon(icFolder).Style(s.Size(13, 13), s.TextColor(colFolderBlue), s.Shrink(0))
								ui.Text(item).TruncateStart().Style(
									s.Grow(1),
									s.MinWidth(0),
									s.Font(colMonoFont),
									s.FontSize(11.5),
									s.SingleLine(true),
								)
								ui.Show(isCur, func() {
									ui.Text("Tab").Style(stKbd)
								})
							})
						})
					})
				})
			})

			// Error banner if listing failed.
			ui.Show(func() bool { return p.errText.Get() != "" }, func() {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Shrink(0),
					s.Margin(8, 10, 0, 10),
					s.Padding(6, 10),
					s.Radius(7),
					s.Background(colDangerSoft),
					s.Align(s.Center),
					s.Gap(8),
				).Children(func() {
					ui.Text(p.errText).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(colDanger), s.SingleLine(true))
					ui.ButtonBase().Style(s.Padding(2, 7), s.Radius(5), s.TextColor(colDanger), s.FontSize(11.5), s.Cursor(s.CursorPointer), s.Hover(s.Background(colRowHover))).
						OnClick(refresh).
						Children(func() { ui.Text(a.trFn("pane.retry")) })
				})
			})

			// Main body: either disconnected empty state or sortable file list.
			ui.Show(
				showEmptyState,
				func() {
					ui.Show(
						func() bool { return !isRemote || !showReconnectOverlay.Get() },
						func() {
							ui.Column().Style(
								s.Grow(1),
								s.Width(s.Fill),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.Padding(28),
								s.Gap(10),
							).Children(func() {
								ui.Show(
									func() bool { return remoteConnStatus.Get() == ftpapp.StatusConnecting },
									func() {
										ui.Box().Style(
											s.Size(48, 48),
											s.Radius(12),
											s.Background(colChipBG),
											s.Align(s.Center),
											s.Justify(s.Center),
										).Children(func() {
											pixelSpinner(7)
										})
									},
									func() {
										ui.Box().Style(
											s.Size(44, 44),
											s.Radius(12),
											s.Background(colChipBG),
											s.Align(s.Center),
											s.Justify(s.Center),
										).Children(func() {
											ui.Icon(icFolder).Style(s.Size(22, 22), s.TextColor(colTextMuted))
										})
									},
								)
								ui.Text(func() string {
									if remoteConnStatus.Get() == ftpapp.StatusConnecting {
										if m, ok := a.activeMachine(); ok {
											return a.trf("pane.connectingTo", m.Alias)
										}
										return a.tr("pane.connecting")
									}
									if m, ok := a.activeMachine(); ok {
										return a.trf("pane.disconnectedOf", m.Alias)
									}
									return a.tr("pane.selectPreset")
								}).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colText))
							})
						},
						func() {
							ui.Box().Style(s.Grow(1), s.Width(s.Fill))
						},
					)
				},
				func() {
					// Sortable table header.
					ui.Row().Style(
						s.Width(s.Fill),
						s.Height(28),
						s.Shrink(0),
						s.Padding(0, 14),
						s.Align(s.Center),
						s.BorderWidth(0, 0, 1, 0),
						s.BorderColor(colDivider),
					).Children(func() {
						a.sortColHeader(p, sortByName, "pane.colName", true, 0)
						a.sortColHeader(p, sortBySize, "pane.colSize", false, 82)
						a.sortColHeader(p, sortByModTime, "pane.colModTime", false, 114)
					})

					// Parent '..' row pinned right above the virtualized file list.
					ui.Show(func() bool { return p.parentPath.Get() != "" }, func() {
						ui.Box().Style(s.Width(s.Fill), s.Shrink(0), s.Padding(4, 6, 1, 6)).Children(func() {
							ui.Row().Style(
								s.Width(s.Fill),
								s.Height(30),
								s.Padding(0, 8),
								s.Radius(6),
								s.Align(s.Center),
								s.BorderWidth(1),
								s.Dynamic(func() s.Attr {
									par := p.parentPath.Get()
									if par != "" && p.folderDrop.Get() == par {
										return s.Of(s.Background(colAccentSoft), s.BorderColor(colAccent))
									}
									return s.Of(s.BorderColor(colTransparent), s.Hover(s.Background(colRowHover)))
								}),
							).OnPointer(func(ev ui.PointerEvent) {
								if ev.Kind == ui.PointerPress && ev.Button == 0 {
									a.activePane.Set(p.side)
									p.clearSelection()
									if ev.Clicks >= 2 {
										if par := p.parentPath.Peek(); par != "" {
											navigate(par)
										}
									}
								}
							}).OnDragOver(func(d fileDrag, over bool) {
								par := p.parentPath.Peek()
								if par == "" {
									return
								}
								if over {
									p.folderDrop.Set(par)
								} else if p.folderDrop.Peek() == par {
									p.folderDrop.Set("")
								}
							}).OnDrop(func(d fileDrag, _ ui.Point) {
								p.dropOver.Set(false)
								p.folderDrop.Set("")
								handleDrop(d, p.parentPath.Peek())
							}).Children(func() {
								ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(7)).Children(func() {
									ui.Icon(icUp).Style(s.Size(14, 14), s.TextColor(colTextMuted), s.Shrink(0))
									ui.Text("..").Style(s.FontSize(12.5), s.TextColor(colTextMuted))
								})
								ui.Text("—").Style(s.Width(82), s.TextAlign(s.End), s.FontSize(11.5), s.TextColor(colTextFaint))
								ui.Text("—").Style(s.Width(114), s.TextAlign(s.End), s.FontSize(11.5), s.TextColor(colTextFaint))
							})
						})
					})

					// Virtualized file list (renders only visible rows) with blank-area deselect & context menu.
					ui.Show(
						func() bool { return len(sortedMemo.Get()) == 0 },
						func() {
							ui.Column().Style(
								s.Grow(1),
								s.MinHeight(0),
								s.Width(s.Fill),
								s.Padding(32, 16),
								s.Align(s.Center),
								s.Gap(10),
							).OnPointer(func(ev ui.PointerEvent) {
								if ev.Kind == ui.PointerPress && ev.Button == 0 {
									a.activePane.Set(p.side)
									p.clearSelection()
								}
							}).ContextMenu(func(m *ui.Menu) {
								if a.canPastePeek() {
									m.Item(a.trPeek("menu.paste")).OnClick(func() { a.pasteInto(p.side, p.path.Peek()) })
									m.Separator()
								}
								if p.side == sideLocal {
									m.Item(a.trPeek("menu.revealLocal")).OnClick(func() { a.openLocalFile(p.path.Peek()) })
								}
								m.Item(a.trPeek("menu.newFolder")).OnClick(func() { a.openMkdirModal(p.side) })
								m.Item(a.trPeek("menu.refresh")).OnClick(refresh)
							}).Children(func() {
								ui.Show(p.loading, func() {
									pixelSpinner(6)
								})
								ui.Text(func() string {
									if p.loading.Get() {
										return a.tr("pane.loading")
									}
									return a.tr("pane.emptyDir")
								}).Style(s.FontSize(12), s.TextColor(colTextFaint))
							})
						},
						func() {
							listEl := ui.List(sortedMemo, func(e ftpapp.FileEntry) string { return e.Path }, func(entry ftpapp.FileEntry, _ ui.ListRow) {
								a.fileEntryRowView(p, entry, sortedMemo, navigate, handleDrop)
							}).
								RowHeight(31).
								RowStyle(s.Padding(0, 6, 1, 6)).
								Style(
									s.Grow(1),
									s.MinHeight(0),
									s.Width(s.Fill),
									s.Padding(2, 0, 8, 0),
								)
							listEl.OnPointer(func(ev ui.PointerEvent) {
								if ev.Kind == ui.PointerPress && ev.Button == 0 {
									a.activePane.Set(p.side)
									p.clearSelection()
								}
							}).ContextMenu(func(m *ui.Menu) {
								if a.canPastePeek() {
									m.Item(a.trPeek("menu.paste")).OnClick(func() { a.pasteInto(p.side, p.path.Peek()) })
									m.Separator()
								}
								if p.side == sideLocal {
									m.Item(a.trPeek("menu.revealLocal")).OnClick(func() { a.openLocalFile(p.path.Peek()) })
								}
								m.Item(a.trPeek("menu.newFolder")).OnClick(func() { a.openMkdirModal(p.side) })
								m.Item(a.trPeek("menu.refresh")).OnClick(refresh)
							})
							p.fileList = listEl
						},
					)
				},
			)
		})

		// Crisp reconnect overlay shown above the blurred remote pane when connection drops.
		if isRemote {
			ui.Show(showReconnectOverlay, func() {
				ui.Column().Style(
					s.Position(s.Absolute),
					s.Top(0),
					s.Right(0),
					s.Bottom(0),
					s.Left(0),
					s.Background(colLostOverlayBG),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Padding(24),
				).OnPointer(func(ev ui.PointerEvent) {
					if ev.Kind == ui.PointerPress {
						a.activePane.Set(p.side)
					}
				}).Children(func() {
					ui.Column().Style(
						s.Padding(20, 24),
						s.Radius(14),
						s.Background(colPopoverBG),
						s.BorderWidth(1),
						s.BorderColor(colCardBorder),
						s.Shadow(s.BoxShadow{Y: 10, Blur: 30, Color: colModalShadow}),
						s.MaxWidth(300),
						s.Align(s.Center),
						s.Gap(10),
					).Children(func() {
						ui.Box().Style(
							s.Size(40, 40),
							s.Radius(10),
							s.Background(colDangerSoft),
							s.Align(s.Center),
							s.Justify(s.Center),
						).Children(func() {
							ui.Icon(icUnplug).Style(s.Size(19, 19), s.TextColor(colDanger))
						})

						ui.Text(a.trFn("pane.connectionLost")).Style(
							s.FontSize(13.5),
							s.FontWeight(s.Semibold),
							s.TextColor(colText),
						)

						ui.Show(func() bool { return lostTargetPath.Get() != "" }, func() {
							ui.Text(lostTargetPath).TruncateStart().Style(
								s.Font(colMonoFont),
								s.FontSize(11.5),
								s.TextColor(colTextMuted),
								s.SingleLine(true),
								s.MaxWidth(248),
							)
						})

						ui.ButtonBase().Style(stPrimaryBtn, s.MarginTop(4)).
							Disabled(isRemoteReconnecting).
							Label(a.trFn("pane.reconnect")).
							OnClick(a.reconnectActiveSession).
							Children(func() {
								ui.Show(
									isRemoteReconnecting,
									func() { pixelSpinnerOnAccent(3.5) },
									func() { ui.Icon(icRefresh).Style(s.Size(13, 13), s.TextColor(colWhite)) },
								)
								ui.Text(func() string {
									if isRemoteReconnecting.Get() {
										return a.tr("pane.reconnecting")
									}
									return a.tr("pane.reconnect")
								})
							})
					})
				})
			})
		}

		// Drop overlay shown when dragging files from the opposite pane over this pane.
		ui.Show(func() bool { return p.dropOver.Get() && p.folderDrop.Get() == "" && !disabled.Get() }, func() {
			ui.Column().PassThrough(true).Style(
				s.Position(s.Absolute),
				s.Top(8),
				s.Right(8),
				s.Bottom(8),
				s.Left(8),
				s.Radius(10),
				s.BorderWidth(2),
				s.BorderStyle(s.Dashed),
				s.BorderColor(colAccent),
				s.Background(colDropOverlayBG),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Gap(6),
			).Children(func() {
				if isRemote {
					ui.Icon(icUpload).Style(s.Size(26, 26), s.TextColor(colAccent))
					ui.Text(a.trFn("pane.dropUpload")).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colAccent))
				} else {
					ui.Icon(icDownload).Style(s.Size(26, 26), s.TextColor(colAccent))
					ui.Text(a.trFn("pane.dropDownload")).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colAccent))
				}
				ui.Text(p.path).Style(s.FontSize(11.5), s.Font(colMonoFont), s.TextColor(colTextMuted), s.SingleLine(true), s.MaxWidth(s.Percent(85)))
			})
		})
	})
}

func (a *appModel) sortColHeader(p *paneState, key sortKey, labelKey string, grow bool, width float32) {
	align := s.Start
	if !grow {
		align = s.End
	}
	btn := ui.ButtonBase().Style(
		s.Height(24),
		s.Align(s.Center),
		s.Justify(align),
		s.Gap(3),
		s.Cursor(s.CursorPointer),
		s.When(grow, s.Grow(1), s.MinWidth(0)),
		s.When(!grow, s.Width(width), s.Shrink(0)),
	).OnClick(func() { p.toggleSort(key) })

	btn.Children(func() {
		ui.Text(func() string {
			label := a.tr(labelKey)
			if p.sortKey.Get() != key {
				return label
			}
			if p.sortAsc.Get() {
				return label + " ↑"
			}
			return label + " ↓"
		}).Style(
			s.FontSize(11),
			s.FontWeight(s.Medium),
			s.TextColor(func() s.Color {
				if p.sortKey.Get() == key {
					return colTextMuted
				}
				return colTextFaint
			}),
		)
	})
}

func (a *appModel) fileEntryRowView(
	p *paneState,
	entry ftpapp.FileEntry,
	sortedMemo ui.Reader[[]ftpapp.FileEntry],
	navigate func(string),
	handleDrop func(fileDrag, string),
) {
	isSelected := ui.NewMemo(func() bool { return p.selected.Has(entry.Path) })
	isDropFolder := ui.NewMemo(func() bool { return entry.IsDir && p.folderDrop.Get() == entry.Path })
	isCut := ui.NewMemo(func() bool {
		clip := a.fileClip.Get()
		if clip.mode != clipCut || clip.side != p.side {
			return false
		}
		if p.side == sideRemote && clip.sessionID != a.activeSessionID.Get() {
			return false
		}
		for _, e := range clip.entries {
			if e.Path == entry.Path {
				return true
			}
		}
		return false
	})
	isPreviewLoading := ui.NewMemo(func() bool {
		if p.side != sideRemote || entry.IsDir {
			return false
		}
		sid := a.activeSessionID.Get()
		return sid != "" && a.previewLoading.Has(sid+"|"+entry.Path)
	})

	row := ui.Row().Style(
		s.Width(s.Fill),
		s.Height(30),
		s.Padding(0, 8),
		s.Radius(6),
		s.Align(s.Center),
		s.BorderWidth(1),
		s.Opacity(func() float32 {
			if isCut.Get() {
				return 0.52
			}
			return 1
		}),
		s.Dynamic(func() s.Attr {
			if isDropFolder.Get() {
				return s.Of(s.Background(colAccentSoft), s.BorderColor(colAccent))
			}
			if isSelected.Get() {
				return s.Of(s.Background(colAccentSoft), s.BorderColor(colAccentRing))
			}
			return s.Of(s.BorderColor(colTransparent), s.Hover(s.Background(colRowHover)))
		}),
	).
		DragFrom(func() any {
			return fileDrag{
				Side:  p.side,
				Paths: p.dragPathsFor(entry.Path),
			}
		}).
		OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind != ui.PointerPress || ev.Button != 0 {
				return
			}
			a.activePane.Set(p.side)
			if ev.Clicks >= 2 {
				if entry.IsDir {
					navigate(entry.Path)
				} else if p.side == sideLocal {
					a.openLocalFile(entry.Path)
				} else {
					a.previewRemoteFile(entry)
				}
				return
			}
			vis := sortedMemo.Peek()
			idx := slices.IndexFunc(vis, func(x ftpapp.FileEntry) bool { return x.Path == entry.Path })
			p.selectEntry(entry.Path, idx, ev.Mods, vis)
		}).
		ContextMenu(func(m *ui.Menu) {
			targets := p.selectedEntriesFor(entry)
			if p.side == sideRemote && len(targets) == 1 && !targets[0].IsDir {
				m.Item(a.trPeek("menu.preview")).OnClick(func() { a.previewRemoteFile(targets[0]) })
			}
			if p.side == sideLocal && len(targets) == 1 {
				m.Item(a.trPeek("menu.revealLocal")).OnClick(func() { a.revealLocalItem(targets[0].Path) })
				m.Separator()
			}
			m.Item(a.trPeek("menu.copy")).OnClick(func() { a.copyEntries(p.side, targets) })
			m.Item(a.trPeek("menu.cut")).OnClick(func() { a.cutEntries(p.side, targets) })
			if a.canPastePeek() {
				pasteDir := p.path.Peek()
				if len(targets) == 1 && targets[0].IsDir {
					pasteDir = targets[0].Path
				}
				m.Item(a.trPeek("menu.paste")).OnClick(func() { a.pasteInto(p.side, pasteDir) })
			}
			m.Separator()
			if len(targets) == 1 {
				m.Item(a.trPeek("menu.rename")).OnClick(func() { a.openRenameModal(p.side, targets[0]) })
			}
			m.Item(a.trPeek("menu.newFolder")).OnClick(func() { a.openMkdirModal(p.side) })
			m.Item(a.trPeek("menu.zip")).OnClick(func() { a.openZipModal(p.side, targets) })
			if a.remoteConnectedPeek() {
				paths := make([]string, len(targets))
				for i, t := range targets {
					paths[i] = t.Path
				}
				if p.side == sideLocal {
					m.Item(a.trPeek("menu.upload")).OnClick(func() { a.startUpload(paths, a.remote.path.Peek()) })
				} else {
					m.Item(a.trPeek("menu.download")).OnClick(func() { a.startDownload(paths, a.local.path.Peek()) })
				}
			}
			m.Separator()
			m.Item(a.trPeek("menu.delete")).Danger().OnClick(func() { a.openDeleteConfirm(p.side, targets) })
		})

	if entry.IsDir {
		row.OnDragOver(func(d fileDrag, over bool) {
			if d.Side == p.side && slices.Contains(d.Paths, entry.Path) {
				return
			}
			if over {
				p.folderDrop.Set(entry.Path)
			} else if p.folderDrop.Peek() == entry.Path {
				p.folderDrop.Set("")
			}
		}).OnDrop(func(d fileDrag, _ ui.Point) {
			p.dropOver.Set(false)
			p.folderDrop.Set("")
			if d.Side == p.side && slices.Contains(d.Paths, entry.Path) {
				return
			}
			handleDrop(d, entry.Path)
		})
	}

	row.Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(7), s.PaddingRight(8)).Children(func() {
			if entry.IsDir {
				ui.Icon(icFolder).Style(s.Size(15, 15), s.TextColor(colFolderBlue), s.Shrink(0))
			} else {
				ui.Icon(icFile).Style(s.Size(14, 14), s.TextColor(colTextMuted), s.Shrink(0))
			}
			ui.Text(entry.Name).Style(
				s.FontSize(12.5),
				s.TextColor(colText),
				s.SingleLine(true),
				s.MinWidth(0),
				s.Shrink(1),
			)
			ui.Show(isPreviewLoading, func() {
				pixelSpinner(2.5)
			})
		})

		sizeText := "—"
		if !entry.IsDir {
			sizeText = formatBytes(entry.Size)
		}
		ui.Text(sizeText).Style(
			s.Width(82),
			s.Shrink(0),
			s.TextAlign(s.End),
			s.FontSize(11.5),
			s.FontFeatures("tnum"),
			s.TextColor(colTextMuted),
			s.SingleLine(true),
		)

		ui.Text(formatModTime(entry.ModTime)).Style(
			s.Width(114),
			s.Shrink(0),
			s.TextAlign(s.End),
			s.FontSize(11.5),
			s.FontFeatures("tnum"),
			s.TextColor(colTextMuted),
			s.SingleLine(true),
		)
	})
}
