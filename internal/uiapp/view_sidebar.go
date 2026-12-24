package uiapp

import (
	"math"
	"runtime"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"ginkgo/internal/ftpapp"
)

func (a *appModel) sidebarView(progress *ui.Animated) {
	c := ui.Current()
	bar := c.TitleBar()

	outer := ui.Row().Style(
		s.Width(func() s.Length {
			w := float32(math.Round(float64(progress.Get() * a.sidebarWidth.Get())))
			return s.Px(w)
		}),
		s.Shrink(0),
		s.Height(s.Fill),
		s.Overflow(s.ClipX),
		s.Position(s.Relative),
	)

	outer.Children(func() {
		ui.Column().Style(
			s.Width(func() s.Length { return s.Px(a.sidebarWidth.Get()) }),
			s.Shrink(0),
			s.Height(s.Fill),
			s.Opacity(func() float32 { return 0.35 + 0.65*progress.Get() }),
		).Children(func() {
			// Sidebar top bar (aligned on Kero's barMid centerline = 30 -> topBar = 60).
			ui.Row().DragWindow().Style(
				s.Height(topBar),
				s.Shrink(0),
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Gap(2),
				s.Dynamic(func() s.Attr {
					tb := bar.Get()
					return s.Padding(0, 12, 0, leadX(tb))
				}),
			).Children(func() {
				if runtime.GOOS == "darwin" {
					ui.Spacer()
				}
				iconButton(icSidebar, 16, a.trFn("sidebar.hide"), stIconBtn, a.toggleSidebar)
				iconButton(icPlus, 16, a.trFn("sidebar.addMachine"), stIconBtn, a.openAddMachineModal)
			})

			// Scrollable machines & preset folders list.
			ui.ScrollView().Style(
				s.Grow(1),
				s.MinHeight(0),
				s.Width(s.Fill),
			).Children(func() {
				ui.Column().Style(
					s.Width(s.Fill),
					s.Padding(2, 10, 10, 10),
					s.Gap(8),
				).Children(func() {
					ui.Show(
						func() bool { return len(a.machines.Get()) == 0 },
						func() {
							ui.Column().Style(
								s.Width(s.Fill),
								s.Padding(28, 12),
								s.Align(s.Center),
								s.Gap(10),
							).Children(func() {
								ui.Icon(icServer).Style(s.Size(24, 24), s.TextColor(colTextMuted))
								ui.Text(a.trFn("sidebar.empty")).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colText))
								ui.ButtonBase().Style(stPrimaryBtn, s.MarginTop(4)).
									Label(a.trFn("sidebar.addMachine")).
									OnClick(a.openAddMachineModal).
									Children(func() {
										ui.Icon(icPlus).Style(s.Size(14, 14), s.TextColor(colWhite))
										ui.Text(a.trFn("sidebar.addMachine"))
									})
							})
						},
						func() {
							ui.For(a.machines, func(m ftpapp.Machine) string { return m.ID }, func(initial ftpapp.Machine) {
								a.machineGroupView(initial.ID)
							})
						},
					)
				})
			})

			// Clean sidebar footer: no divider, no count, no shortcut — only the Settings gear icon.
			ui.Row().Style(
				s.Height(36),
				s.Shrink(0),
				s.Width(s.Fill),
				s.Padding(0, 10, 4, 10),
				s.Align(s.Center),
			).Children(func() {
				iconButton(icSettings, 16, a.trFn("sidebar.settings"), stIconBtn, a.openSettingsModal)
			})
		})

		// Resizable right edge handle.
		var dragStartX float32
		var dragStartW float32
		dragging := false
		ui.Box().Style(
			s.Position(s.Absolute),
			s.Top(0),
			s.Bottom(0),
			s.Right(0),
			s.Width(6),
			s.Cursor(s.CursorResizeEW),
			s.Hover(s.Background(colAccentSoft)),
		).OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button != 0 {
					return
				}
				if ev.Clicks >= 2 {
					a.sidebarWidth.Set(248)
					a.persistSidebarWidth(248)
					return
				}
				dragging = true
				dragStartX = ev.Window.X
				dragStartW = a.sidebarWidth.Peek()
			case ui.PointerMove:
				if dragging {
					next := dragStartW + (ev.Window.X - dragStartX)
					next = min(max(next, 190), 420)
					a.sidebarWidth.Set(float32(math.Round(float64(next))))
				}
			case ui.PointerRelease, ui.PointerCancel:
				if dragging {
					dragging = false
					a.persistSidebarWidth(a.sidebarWidth.Peek())
				}
			}
		})
	})
}

func (a *appModel) machineGroupView(machineID string) {
	findMachine := func() ftpapp.Machine {
		for _, m := range a.machines.Get() {
			if m.ID == machineID {
				return m
			}
		}
		return ftpapp.Machine{}
	}
	peekMachine := func() ftpapp.Machine {
		for _, m := range a.machines.Peek() {
			if m.ID == machineID {
				return m
			}
		}
		return ftpapp.Machine{}
	}

	collapsed := ui.NewMemo(func() bool { return findMachine().Collapsed })
	foldersMemo := ui.NewMemoFunc(func() []ftpapp.PresetFolder {
		return slices.Clone(findMachine().Folders)
	}, func(x, y []ftpapp.PresetFolder) bool {
		return slices.Equal(x, y)
	})
	isConnected := ui.NewMemo(func() bool {
		return a.machineHasConnection(machineID)
	})

	chevAngle := ui.AnimateTo(func() float32 {
		if collapsed.Get() {
			return 0
		}
		return 90
	}, snappyMotion)

	// Menu shown ONLY on the '...' button (no right-click menu on machine, no duplicate 'add folder' item).
	buildMachineMenu := func(menu *ui.Menu) {
		m := peekMachine()
		if m.ID == "" {
			return
		}
		menu.Item(a.trPeek("sidebar.edit")).OnClick(func() { a.openEditMachineModal(m) })
		if a.machineHasDisconnectablePeek(machineID) {
			menu.Item(a.trPeek("sidebar.disconnect")).OnClick(func() { a.disconnectMachine(machineID) })
		}
		menu.Separator()
		menu.Item(a.trPeek("sidebar.delete")).Danger().OnClick(func() { a.confirmDeleteMachine(m) })
	}

	menuOpen := ui.NewSignal(false)

	ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
		// Collapsible machine header row (no status dot, no protocol tag, no right-click menu).
		hdr := ui.Row().Group().Style(
			s.Width(s.Fill),
			s.Height(28),
			s.Padding(0, 4, 0, 6),
			s.Radius(7),
			s.Align(s.Center),
			s.Gap(5),
			s.Cursor(s.CursorPointer),
			s.Dynamic(func() s.Attr {
				if menuOpen.Get() {
					return s.Background(colRowHover)
				}
				return s.Hover(s.Background(colRowHover))
			}),
		).
			OnClick(func() { a.toggleMachineCollapse(machineID) })

		hdr.Children(func() {
			ui.Icon(icChevRight).Style(
				s.Size(12, 12),
				s.Shrink(0),
				s.TextColor(colTextFaint),
				s.Rotate(chevAngle.Get),
			)

			ui.Text(func() string { return findMachine().Alias }).Style(
				s.Grow(1),
				s.MinWidth(0),
				s.FontSize(12.5),
				s.FontWeight(s.Semibold),
				s.SingleLine(true),
				s.TextColor(func() s.Color {
					if isConnected.Get() {
						return colText
					}
					return colTextMuted
				}),
			)

			// Hover actions on right side of machine name: '+' to add folder & '...' floating menu button.
			ui.Row().Style(
				s.Align(s.Center),
				s.Gap(1),
				s.Shrink(0),
				s.Dynamic(func() s.Attr {
					if menuOpen.Get() {
						return s.Opacity(1)
					}
					return s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)))
				}),
			).Children(func() {
				ui.ButtonBase().Style(stIconBtnSm).
					Label(a.trFn("sidebar.addFolder")).
					Tooltip(a.trFn("sidebar.addFolder")).
					OnClick(func() {
						if m := peekMachine(); m.ID != "" {
							a.openAddFolderModal(m, "")
						}
					}).
					Children(func() { ui.Icon(icPlus).Style(s.Size(13, 13)) })

				ui.ButtonBase().Style(stIconBtnSm).
					Label(a.trFn("sidebar.more")).
					Tooltip(a.trFn("sidebar.more")).
					PopoverMenuButton(buildMachineMenu, ui.PopoverMenuButtonOptions{
						Placement: ui.Placement{Align: s.End, Offset: 4},
						Open:      menuOpen,
					}).
					Children(func() { ui.Icon(icMore).Style(s.Size(13, 13)) })
			})
		})

		// Preset folders under this machine.
		ui.Show(func() bool { return !collapsed.Get() }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(1)).Children(func() {
				ui.For(foldersMemo, func(f ftpapp.PresetFolder) string { return f.ID }, func(folder ftpapp.PresetFolder) {
					a.presetFolderRowView(machineID, folder, findMachine, peekMachine)
				})
			})
		})
	})
}

func (a *appModel) presetFolderRowView(
	machineID string,
	folder ftpapp.PresetFolder,
	findMachine func() ftpapp.Machine,
	peekMachine func() ftpapp.Machine,
) {
	// Per-folder session status: each preset directory has its own independent session!
	folderStatus := ui.NewMemo(func() ftpapp.ConnectionStatus {
		if st, ok := a.connections.Get()[folder.ID]; ok {
			return st.Status
		}
		return ftpapp.StatusDisconnected
	})
	isFolderConnected := ui.NewMemo(func() bool { return folderStatus.Get() == ftpapp.StatusConnected })
	isFolderConnecting := ui.NewMemo(func() bool { return folderStatus.Get() == ftpapp.StatusConnecting })
	isFolderLost := ui.NewMemo(func() bool { return folderStatus.Get() == ftpapp.StatusLost })

	isSelected := ui.NewMemo(func() bool {
		return a.activeSessionID.Get() == folder.ID
	})

	canDelete := ui.NewMemo(func() bool { return len(findMachine().Folders) > 1 })

	row := ui.Row().Group().Style(
		s.Width(s.Fill),
		s.Height(31),
		s.Padding(0, 6, 0, 22),
		s.Radius(7),
		s.Align(s.Center),
		s.Gap(7),
		s.Cursor(s.CursorPointer),
		s.BorderWidth(1),
		s.Dynamic(func() s.Attr {
			if isSelected.Get() {
				return s.Of(
					s.Background(colRowSelected),
					s.BorderColor(colRowSelBorder),
					s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: colRowSelShadow}),
				)
			}
			return s.Of(
				s.Background(colTransparent),
				s.BorderColor(colTransparent),
				s.Hover(s.Background(colRowHover)),
			)
		}),
	).
		Tooltip(folder.Path).
		OnClick(func() {
			if m := peekMachine(); m.ID != "" {
				a.selectFolder(m, folder)
			}
		}).
		ContextMenu(func(menu *ui.Menu) {
			if isFolderLost.Peek() {
				menu.Item(a.trPeek("pane.reconnect")).OnClick(func() {
					if m := peekMachine(); m.ID != "" {
						a.selectFolder(m, folder)
					}
				})
				menu.Item(a.trPeek("sidebar.disconnect")).Danger().OnClick(func() {
					a.disconnectSession(folder.ID)
				})
				return
			}
			if isFolderConnected.Peek() {
				menu.Item(a.trPeek("sidebar.disconnect")).Danger().OnClick(func() {
					a.disconnectSession(folder.ID)
				})
			}
		})

	row.Children(func() {
		ui.Icon(icFolder).Style(
			s.Size(14, 14),
			s.Shrink(0),
			s.TextColor(func() s.Color {
				if isSelected.Get() {
					return colAccent
				}
				return colTextMuted
			}),
		)

		// Priority: keep directory display name intact (Shrink(0)); truncate leading part of path first (TruncateStart + Shrink(1)).
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(6), s.Overflow(s.ClipX)).Children(func() {
			ui.Text(folder.Name).Style(
				s.FontSize(12.5),
				s.FontWeight(s.Medium),
				s.TextColor(colText),
				s.SingleLine(true),
				s.Shrink(0),
			)
			if folder.Name != folder.Path {
				ui.Text(folder.Path).TruncateStart().Style(
					s.FontSize(11),
					s.Font(colMonoFont),
					s.TextColor(colTextFaint),
					s.SingleLine(true),
					s.MinWidth(0),
					s.Shrink(1),
				)
			}
		})

		ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Shrink(0)).Children(func() {
			// Connecting: tiny theme-colored pixel-art spinner right in the green dot slot!
			ui.Show(isFolderConnecting, func() {
				pixelSpinner(2.5)
			})
			// Connected: plain solid green circle (no outer glow ring).
			ui.Show(isFolderConnected, func() {
				ui.Box().Style(
					s.Size(7, 7),
					s.Radius(99),
					s.Background(colGreen),
				)
			})
			// Connection lost: plain solid red circle.
			ui.Show(isFolderLost, func() {
				ui.Box().Style(
					s.Size(7, 7),
					s.Radius(99),
					s.Background(colDanger),
				)
			})

			ui.ButtonBase().Style(
				s.Width(22),
				s.Height(22),
				s.Radius(5),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.TextColor(colTextMuted),
				s.Opacity(0),
				s.Dynamic(func() s.Attr {
					if canDelete.Get() {
						return s.Of(
							s.Cursor(s.CursorPointer),
							s.GroupHover(s.Opacity(1)),
							s.Hover(s.Background(colDangerSoft), s.TextColor(colDanger)),
							s.Pressed(s.Background(colRowPressed)),
						)
					}
					return s.Of(
						s.Cursor(s.CursorDefault),
						s.GroupHover(s.Opacity(0.32)),
					)
				}),
			).
				Label(a.trFn("sidebar.deleteFolder")).
				Tooltip(func() string {
					if canDelete.Get() {
						return a.tr("sidebar.delete")
					}
					return a.tr("sidebar.keepOne")
				}).
				OnClick(func() {
					if m := peekMachine(); m.ID != "" && len(m.Folders) > 1 {
						a.confirmDeletePresetFolder(m, folder)
					}
				}).
				Children(func() { ui.Icon(icTrash).Style(s.Size(12, 12)) })
		})
	})
}

func iconButton[V ui.StringValue](svg *ui.SVG, size float32, tooltip V, st s.Attr, fn func()) ui.Element {
	return ui.ButtonBase().
		Style(st).
		Label(tooltip).
		Tooltip(tooltip).
		OnClick(fn).
		Children(func() {
			ui.Icon(svg).Style(s.Size(s.Px(size), s.Px(size)))
		})
}
