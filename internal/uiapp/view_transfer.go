package uiapp

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"ginkgo/internal/ftpapp"
)

func (a *appModel) transferPanelView() {
	panelHeight := ui.AnimateTo(func() float32 {
		if len(a.transfers.Get()) == 0 {
			return 0
		}
		if a.transferCollapsed.Get() {
			return 36
		}
		return 216
	}, panelMotion)

	hasTasks := ui.NewMemo(func() bool { return len(a.transfers.Get()) > 0 })

	ui.Column().Style(
		s.Width(s.Fill),
		s.Shrink(0),
		s.Height(func() s.Length { return s.Px(float32(math.Round(float64(panelHeight.Get())))) }),
		s.Overflow(s.Clip),
		s.Background(colPaneSubtle),
		s.Dynamic(func() s.Attr {
			if hasTasks.Get() {
				return s.Of(s.BorderWidth(1, 0, 0, 0), s.BorderColor(colDivider))
			}
			return s.BorderWidth(0)
		}),
	).Children(func() {
		ui.Show(hasTasks, func() {
			// Header strip (always visible even when collapsed to bottom).
			ui.Row().Style(
				s.Width(s.Fill),
				s.Height(36),
				s.Shrink(0),
				s.Padding(0, 10, 0, 12),
				s.Align(s.Center),
				s.Gap(8),
				s.Cursor(s.CursorPointer),
				s.Dynamic(func() s.Attr {
					if a.transferCollapsed.Get() {
						return s.BorderWidth(0)
					}
					return s.Of(s.BorderWidth(0, 0, 1, 0), s.BorderColor(colDivider))
				}),
			).OnClick(func() { a.transferCollapsed.Set(!a.transferCollapsed.Peek()) }).Children(func() {
				ui.Text(a.trFn("transfer.title")).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colText), s.Shrink(0))

				ui.Text(func() string {
					tasks := a.transfers.Get()
					active := 0
					var totalSpeed float64
					for _, t := range tasks {
						if t.Status == ftpapp.TransferRunning || t.Status == ftpapp.TransferQueued {
							active++
							if t.Status == ftpapp.TransferRunning {
								totalSpeed += t.SpeedBps
							}
						}
					}
					if active > 0 {
						return a.trf("transfer.running", active, formatSpeed(totalSpeed))
					}
					return a.trf("transfer.total", len(tasks))
				}).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(colTextMuted), s.SingleLine(true))

				// Compact aggregate progress bar while active.
				ui.Show(func() bool {
					for _, t := range a.transfers.Get() {
						if t.Status == ftpapp.TransferRunning || t.Status == ftpapp.TransferQueued {
							return true
						}
					}
					return false
				}, func() {
					ui.Box().Style(
						s.Width(84),
						s.Height(4),
						s.Radius(99),
						s.Background(colChipBG),
						s.Overflow(s.Clip),
						s.Shrink(0),
					).Children(func() {
						ui.Box().Style(
							s.Height(s.Fill),
							s.Radius(99),
							s.Background(colAccent),
							s.Width(func() s.Length {
								var total, done int64
								for _, t := range a.transfers.Get() {
									if t.Status == ftpapp.TransferRunning || t.Status == ftpapp.TransferQueued {
										if t.TotalBytes > 0 {
											total += t.TotalBytes
										}
										if t.Transferred > 0 {
											done += t.Transferred
										}
									}
								}
								if total <= 0 {
									return s.Percent(0)
								}
								pct := float32(done) * 100 / float32(total)
								return s.Percent(min(max(pct, 0), 100))
							}),
						)
					})
				})

				ui.Spacer()

				// Clear all finished/canceled/failed button when expanded.
				ui.Show(func() bool {
					if a.transferCollapsed.Get() {
						return false
					}
					for _, t := range a.transfers.Get() {
						if t.Status != ftpapp.TransferRunning && t.Status != ftpapp.TransferQueued {
							return true
						}
					}
					return false
				}, func() {
					ui.ButtonBase().Style(
						s.Padding(3, 8),
						s.Radius(5),
						s.FontSize(11.5),
						s.TextColor(colTextMuted),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(colRowHover), s.TextColor(colText)),
					).OnClick(a.clearFinishedTransfers).Children(func() {
						ui.Text(a.trFn("transfer.clearAll"))
					})
				})

				// Collapse/expand arrow button at top-right.
				ui.ButtonBase().Style(stIconBtnSm).
					Label(func() string {
						if a.transferCollapsed.Get() {
							return a.tr("transfer.expandLbl")
						}
						return a.tr("transfer.collapseLbl")
					}).
					Tooltip(func() string {
						if a.transferCollapsed.Get() {
							return a.tr("transfer.expand")
						}
						return a.tr("transfer.collapse")
					}).
					OnClick(func() { a.transferCollapsed.Set(!a.transferCollapsed.Peek()) }).
					Children(func() {
						ui.Show(
							a.transferCollapsed,
							func() { ui.Icon(icChevUp).Style(s.Size(15, 15)) },
							func() { ui.Icon(icChevDown).Style(s.Size(15, 15)) },
						)
					})
			})

			// Scrollable transfer rows.
			ui.Show(func() bool { return !a.transferCollapsed.Get() }, func() {
				ui.ScrollView().Style(
					s.Grow(1),
					s.MinHeight(0),
					s.Width(s.Fill),
				).Children(func() {
					ui.Column().Style(
						s.Width(s.Fill),
						s.Padding(2, 6, 6, 6),
						s.Gap(0),
					).Children(func() {
						ui.For(a.transfers, func(t ftpapp.TransferTask) string { return t.ID }, func(initial ftpapp.TransferTask) {
							a.transferRowView(initial.ID)
						})
					})
				})
			})
		})
	})
}

func (a *appModel) transferRowView(taskID string) {
	taskMemo := ui.NewMemo(func() ftpapp.TransferTask {
		for _, t := range a.transfers.Get() {
			if t.ID == taskID {
				return t
			}
		}
		return ftpapp.TransferTask{}
	})

	isActive := ui.NewMemo(func() bool {
		st := taskMemo.Get().Status
		return st == ftpapp.TransferRunning || st == ftpapp.TransferQueued
	})

	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(7, 10),
		s.Radius(6),
		s.Background(colTransparent),
		s.Hover(s.Background(colRowHover)),
		s.Align(s.Center),
		s.Gap(10),
		s.Cursor(s.CursorPointer),
	).OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks >= 2 {
			a.revealTransferTask(taskMemo.Peek())
		}
	}).Children(func() {
		// Direction icon.
		ui.Box().Style(s.Size(20, 20), s.Align(s.Center), s.Justify(s.Center), s.Shrink(0)).Children(func() {
			ui.Show(
				func() bool { return taskMemo.Get().Direction == ftpapp.TransferUpload },
				func() { ui.Icon(icUpload).Style(s.Size(14, 14), s.TextColor(colAccent)) },
				func() { ui.Icon(icDownload).Style(s.Size(14, 14), s.TextColor(colGreen)) },
			)
		})

		// Filename & destination subtitle.
		ui.Column().Style(s.Grow(1.3), s.Basis(0), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Text(func() string { return taskMemo.Get().FileName }).Style(
				s.FontSize(12),
				s.FontWeight(s.Medium),
				s.TextColor(colText),
				s.SingleLine(true),
			)
			ui.Text(func() string {
				t := taskMemo.Get()
				sub := t.MachineAlias
				if t.Error != "" {
					sub += " · " + t.Error
				}
				return sub
			}).Style(s.FontSize(11), s.TextColor(colTextFaint), s.SingleLine(true))
		})

		// Progress bar + transferred/total bytes.
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(130), s.Gap(4)).Children(func() {
			ui.Box().Style(
				s.Width(s.Fill),
				s.Height(5),
				s.Radius(99),
				s.Background(colChipBG),
				s.Overflow(s.Clip),
			).Children(func() {
				ui.Box().Style(
					s.Height(s.Fill),
					s.Radius(99),
					s.Width(func() s.Length {
						t := taskMemo.Get()
						if t.Status == ftpapp.TransferCompleted {
							return s.Percent(100)
						}
						return s.Percent(float32(min(max(t.Percent, 0), 100)))
					}),
					s.Background(func() s.Color {
						switch taskMemo.Get().Status {
						case ftpapp.TransferCompleted:
							return colGreen
						case ftpapp.TransferFailed, ftpapp.TransferCanceled:
							return colDanger
						default:
							return colAccent
						}
					}),
				)
			})
			ui.Text(func() string {
				t := taskMemo.Get()
				totalStr := "—"
				if t.TotalBytes > 0 {
					totalStr = formatBytes(t.TotalBytes)
				}
				return fmt.Sprintf("%s / %s", formatBytes(t.Transferred), totalStr)
			}).Style(s.FontSize(10.5), s.FontFeatures("tnum"), s.TextColor(colTextFaint))
		})

		// Live transfer speed.
		ui.Text(func() string {
			t := taskMemo.Get()
			if t.Status == ftpapp.TransferRunning {
				return formatSpeed(t.SpeedBps)
			}
			return "—"
		}).Style(
			s.Width(92),
			s.Shrink(0),
			s.TextAlign(s.End),
			s.FontSize(11.5),
			s.FontWeight(s.Medium),
			s.FontFeatures("tnum"),
			s.TextColor(colText),
		)

		// Status / percent text.
		ui.Text(func() string {
			t := taskMemo.Get()
			switch t.Status {
			case ftpapp.TransferRunning:
				return fmt.Sprintf("%d%%", int(math.Round(min(max(t.Percent, 0), 100))))
			case ftpapp.TransferQueued:
				return a.tr("transfer.queued")
			case ftpapp.TransferCompleted:
				return a.tr("transfer.completed")
			case ftpapp.TransferCanceled:
				return a.tr("transfer.canceled")
			default:
				return a.tr("transfer.failed")
			}
		}).Style(
			s.Width(54),
			s.Shrink(0),
			s.TextAlign(s.End),
			s.FontSize(11),
			s.FontWeight(s.Medium),
			s.FontFeatures("tnum"),
			s.TextColor(func() s.Color {
				switch taskMemo.Get().Status {
				case ftpapp.TransferRunning:
					return colAccent
				case ftpapp.TransferCompleted:
					return colGreen
				case ftpapp.TransferFailed:
					return colDanger
				default:
					return colTextFaint
				}
			}),
		)

		// Right action button: Cancel when active, Clear/Remove when completed/canceled/failed.
		ui.Box().Style(s.Size(24, 24), s.Align(s.Center), s.Justify(s.Center), s.Shrink(0)).Children(func() {
			ui.Show(
				isActive,
				func() {
					iconButton(icClose, 13, a.trFn("transfer.cancel"), stIconBtnDanger, func() {
						a.cancelTransfer(taskID)
					})
				},
				func() {
					iconButton(icClose, 13, a.trFn("transfer.clear"), stIconBtnSm, func() {
						a.removeTransfer(taskID)
					})
				},
			)
		})
	})
}
