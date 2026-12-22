package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *appModel) modalsView() {
	// Keep port in sync with protocol when adding a new machine (until user edits port).
	ui.Watch(func() int { return a.mfProtocolIdx.Get() }, func(idx, _ int) {
		if a.machineModalOpen.Peek() && !a.mfPortTouched {
			if idx == 2 {
				a.mfPort.Set("22")
			} else {
				a.mfPort.Set("21")
			}
		}
	})

	// Persist language whenever the user changes the language dropdown in Settings.
	ui.Watch(func() string { return a.language.Get() }, func(lang, prev string) {
		if prev != "" && lang != prev {
			a.persistLanguage(lang)
		}
	})

	a.machineModalView()
	a.folderModalView()
	a.settingsModalView()
	a.renameModalView()
	a.mkdirModalView()
	a.zipModalView()
	a.confirmModalView()
}

func (a *appModel) modalShell(open *ui.Signal[bool], width float32, title func() string, body func(), footer func()) {
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		backdrop.Style(
			s.Background(colOverlay),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Padding(20),
		)
		panel.Style(
			s.Width(s.Px(width)),
			s.MaxWidth(s.Percent(92)),
			s.Radius(14),
			s.Background(colPopoverBG),
			s.BorderWidth(1),
			s.BorderColor(colCardBorder),
			s.Shadow(s.BoxShadow{Y: 14, Blur: 40, Color: colModalShadow}),
			s.Overflow(s.Clip),
		)

		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(14, 18, 12, 18),
			s.Align(s.Center),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(colDivider),
		).Children(func() {
			ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText))
			ui.Spacer()
			iconButton(icClose, 15, a.trFn("common.close"), stIconBtnSm, func() { open.Set(false) })
		})

		ui.Column().Style(s.Width(s.Fill), s.Padding(16, 18), s.Gap(11)).Children(body)

		if footer != nil {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(12, 18, 15, 18),
				s.Justify(s.End),
				s.Gap(8),
				s.BorderWidth(1, 0, 0, 0),
				s.BorderColor(colDivider),
			).Children(footer)
		}
	})
}

var stBorderlessInput = s.Of(
	s.Height(34),
	s.Grow(1),
	s.MinWidth(0),
	s.Padding(0),
	s.Background(colTransparent),
	s.BorderWidth(0),
	s.FontSize(13),
	s.TextColor(colText),
)

func (a *appModel) machineModalView() {
	a.modalShell(a.machineModalOpen, 444, func() string {
		if a.machineModalEditID.Get() == "" {
			return a.tr("machine.addTitle")
		}
		return a.tr("machine.editTitle")
	}, func() {
		isAdd := a.machineModalEditID.Peek() == ""

		// Card 1: Apple-native grouped borderless table (Alias, Address, Username, Password, optional SSH Key).
		tableCard(func() {
			// Row 1: Alias *
			a.tableRow("machine.rowAlias", true, false, func(setFocus func(bool)) {
				in := ui.TextInputBase(a.mfAlias).
					Placeholder(a.trFn("machine.aliasPH")).
					OnSubmit(a.submitMachineModal)
				in.Style(stBorderlessInput).AutoFocus().OnFocus(setFocus)
			})

			// Row 2: Address * (Protocol dropdown | Host | : Port)
			a.tableRow("machine.rowAddress", true, true, func(setFocus func(bool)) {
				protoNames := []string{"FTP", "FTPS", "SFTP"}
				protoMenuOpen := ui.NewSignal(false)
				ui.ButtonBase().Group().Style(
					s.Height(26),
					s.Padding(0, 2, 0, 7),
					s.Gap(4),
					s.Radius(13),
					s.Align(s.Center),
					s.Shrink(0),
					s.Cursor(s.CursorPointer),
					s.Dynamic(func() s.Attr {
						if protoMenuOpen.Get() {
							return s.Background(colRowPressed)
						}
						return s.Of(
							s.Background(colTransparent),
							s.Hover(s.Background(colRowHover)),
							s.Pressed(s.Background(colRowPressed)),
						)
					}),
				).
					Label(a.trFn("machine.protocol")).
					PopoverMenuButton(func(m *ui.Menu) {
						cur := a.mfProtocolIdx.Peek()
						for i, label := range protoNames {
							idx := i
							m.Item(label).Checked(cur == idx).OnClick(func() {
								a.mfProtocolIdx.Set(idx)
							})
						}
					}, ui.PopoverMenuButtonOptions{
						Placement: ui.Placement{Align: s.Start, Offset: 4},
						Open:      protoMenuOpen,
					}).
					Children(func() {
						ui.Text(func() string {
							idx := a.mfProtocolIdx.Get()
							if idx < 0 || idx >= len(protoNames) {
								idx = 0
							}
							return protoNames[idx]
						}).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(colText), s.SingleLine(true))
						ui.Box().Style(
							s.Size(20, 20),
							s.Radius(10),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Shrink(0),
							s.Dynamic(func() s.Attr {
								if protoMenuOpen.Get() {
									return s.Background(colTransparent)
								}
								return s.Of(s.Background(colChipBG), s.GroupHover(s.Background(colTransparent)))
							}),
						).Children(func() {
							ui.Icon(icChevronsUpDown).Style(s.Size(12, 12), s.TextColor(colTextMuted))
						})
					})

				// Vertical hairline between protocol and host.
				ui.Box().Style(s.Width(1), s.Height(16), s.Background(colDivider), s.Shrink(0), s.MarginX(4))

				hostIn := ui.TextInputBase(a.mfHost).
					Placeholder("192.168.1.10").
					OnSubmit(a.submitMachineModal)
				hostIn.Style(stBorderlessInput, s.Font(colMonoFont), s.FontSize(12.5)).OnFocus(setFocus)

				ui.Text(":").Style(s.Font(colMonoFont), s.FontSize(12.5), s.TextColor(colTextFaint), s.Shrink(0), s.MarginX(2))

				portIn := ui.TextInputBase(a.mfPort).
					Placeholder("21").
					OnChange(func() { a.mfPortTouched = true }).
					OnSubmit(a.submitMachineModal)
				portIn.Style(
					s.Height(34),
					s.Width(44),
					s.Shrink(0),
					s.Padding(0),
					s.Background(colTransparent),
					s.BorderWidth(0),
					s.Font(colMonoFont),
					s.FontSize(12.5),
					s.TextColor(colText),
				).OnFocus(setFocus)
			})

			// Row 3: Username
			a.tableRow("machine.username", false, true, func(setFocus func(bool)) {
				in := ui.TextInputBase(a.mfUsername).
					Placeholder(func() string {
						if a.mfProtocolIdx.Get() == 2 {
							return "root"
						}
						return a.tr("machine.anonPH")
					}).
					OnSubmit(a.submitMachineModal)
				in.Style(stBorderlessInput).OnFocus(setFocus)
			})

			// Row 4: Password
			a.tableRow("machine.password", false, true, func(setFocus func(bool)) {
				in := ui.TextInputBase(a.mfPassword).
					Password(true).
					Placeholder("••••••••").
					OnSubmit(a.submitMachineModal)
				in.Style(stBorderlessInput).OnFocus(setFocus)
			})

			// Row 5: SSH Private Key (SFTP only)
			ui.Show(func() bool { return a.mfProtocolIdx.Get() == 2 }, func() {
				a.tableRow("machine.rowSSHKey", false, true, func(setFocus func(bool)) {
					in := ui.TextInputBase(a.mfPrivateKey).
						Placeholder("~/.ssh/id_ed25519").
						OnSubmit(a.submitMachineModal)
					in.Style(stBorderlessInput, s.Font(colMonoFont), s.FontSize(12.5)).OnFocus(setFocus)
					iconButton(icFolderOpen, 15, a.trFn("machine.pickKey"), stIconBtnSm, a.pickSSHKeyFile)
				})
			})
		})

		// Card 2: Default Directory + Display Name (Add mode only).
		if isAdd {
			tableCard(func() {
				a.tableRow("machine.defaultDir", true, false, func(setFocus func(bool)) {
					in := ui.TextInputBase(a.mfDefaultDir).
						Placeholder("~").
						OnSubmit(a.submitMachineModal)
					in.Style(stBorderlessInput, s.Font(colMonoFont), s.FontSize(12.5)).OnFocus(setFocus)
				})

				a.tableRow("machine.rowFolderName", true, true, func(setFocus func(bool)) {
					in := ui.TextInputBase(a.mfFolderName).
						Placeholder(a.trFn("machine.folderNamePH")).
						OnSubmit(a.submitMachineModal)
					in.Style(stBorderlessInput).OnFocus(setFocus)
				})
			})
		}

		// Connection test feedback banner.
		ui.Show(func() bool { return a.mfTestMsg.Get() != "" }, func() {
			ui.Box().Style(
				s.Width(s.Fill),
				s.Padding(7, 10),
				s.Radius(7),
				s.Background(func() s.Color {
					if a.mfTestOK.Get() {
						return colGreenGlow
					}
					return colDangerSoft
				}),
			).Children(func() {
				ui.Text(a.mfTestMsg).Style(
					s.FontSize(12),
					s.TextColor(func() s.Color {
						if a.mfTestOK.Get() {
							return colGreen
						}
						return colDanger
					}),
				)
			})
		})

		errorBanner(a.mfError)
	}, func() {
		submitKey := "common.add"
		if a.machineModalEditID.Peek() != "" {
			submitKey = "common.save"
		}
		// Test button anchored at bottom-left (with pixel-art spinner while testing); Cancel & Add/Save at bottom-right.
		ui.ButtonBase().Style(stSecondaryBtn).
			Disabled(a.mfTesting).
			Label(a.trFn("machine.testConn")).
			OnClick(a.testMachineConnection).
			Children(func() {
				ui.Show(a.mfTesting, func() {
					pixelSpinner(3.5)
				})
				ui.Text(func() string {
					if a.mfTesting.Get() {
						return a.tr("machine.testing")
					}
					return a.tr("machine.testConn")
				})
			})
		ui.Spacer()
		ui.ButtonBase().Style(stSecondaryBtn).Label(a.trFn("common.cancel")).
			OnClick(func() { a.machineModalOpen.Set(false) }).
			Children(func() { ui.Text(a.trFn("common.cancel")) })
		ui.ButtonBase().Style(stPrimaryBtn).Label(a.trFn(submitKey)).
			OnClick(a.submitMachineModal).
			Children(func() { ui.Text(a.trFn(submitKey)) })
	})
}

func tableCard(content func()) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Radius(10),
		s.Background(colPaneSubtle),
		s.BorderWidth(1),
		s.BorderColor(colDivider),
		s.Overflow(s.Clip),
	).Children(content)
}

func (a *appModel) tableRow(labelKey string, required bool, topDivider bool, field func(setFocus func(bool))) {
	focused := ui.NewSignal(false)
	if topDivider {
		ui.Box().Style(
			s.Width(s.Fill),
			s.Height(1),
			s.MarginLeft(14),
			s.Background(colDivider),
		)
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(40),
		s.Padding(0, 12, 0, 14),
		s.Align(s.Center),
		s.Gap(10),
		s.Dynamic(func() s.Attr {
			if focused.Get() {
				return s.Background(colAccentSoft)
			}
			return s.Background(colTransparent)
		}),
	).Children(func() {
		ui.Row().Style(s.Width(76), s.Shrink(0), s.Align(s.Center), s.Gap(3)).Children(func() {
			ui.Text(a.trFn(labelKey)).Style(
				s.FontSize(12.5),
				s.FontWeight(s.Medium),
				s.TextColor(func() s.Color {
					if focused.Get() {
						return colAccent
					}
					return colTextMuted
				}),
				s.SingleLine(true),
			)
			if required {
				ui.Text("*").Style(s.FontSize(12), s.TextColor(colDanger))
			}
		})
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(4)).Children(func() {
			field(focused.Set)
		})
	})
}

func (a *appModel) folderModalView() {
	a.modalShell(a.folderModalOpen, 400, func() string {
		return a.trf("folder.addTitle", a.folderModalAlias.Get())
	}, func() {
		tableCard(func() {
			// 1. Remote directory path (required).
			a.tableRow("machine.defaultDir", true, false, func(setFocus func(bool)) {
				in := ui.TextInputBase(a.ffPath).
					Placeholder("/var/www/app").
					OnSubmit(a.submitFolderModal)
				in.Style(stBorderlessInput, s.Font(colMonoFont), s.FontSize(12.5)).AutoFocus().OnFocus(setFocus)
			})

			// 2. Folder Display Name (required).
			a.tableRow("machine.rowFolderName", true, true, func(setFocus func(bool)) {
				in := ui.TextInputBase(a.ffName).
					Placeholder(a.trFn("folder.namePH")).
					OnSubmit(a.submitFolderModal)
				in.Style(stBorderlessInput).OnFocus(setFocus)
			})
		})

		errorBanner(a.ffError)
	}, func() {
		ui.ButtonBase().Style(stSecondaryBtn).Label(a.trFn("common.cancel")).
			OnClick(func() { a.folderModalOpen.Set(false) }).
			Children(func() { ui.Text(a.trFn("common.cancel")) })
		ui.ButtonBase().Style(stPrimaryBtn).Label(a.trFn("folder.addBtn")).
			OnClick(a.submitFolderModal).
			Children(func() { ui.Text(a.trFn("folder.addBtn")) })
	})
}

func (a *appModel) settingsModalView() {
	// Kero-style sidebar Settings dialog: left navigation (General / Appearance) + right content pane.
	ui.DialogBase(a.settingsOpen, func(backdrop, panel ui.Element) {
		backdrop.Style(
			s.Background(colOverlay),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Padding(20),
		)
		panel.Style(
			s.Width(580),
			s.Height(390),
			s.MaxWidth(s.Percent(92)),
			s.Radius(14),
			s.Background(colCardBG),
			s.BorderWidth(1),
			s.BorderColor(colCardBorder),
			s.Shadow(s.BoxShadow{Y: 16, Blur: 44, Color: colModalShadow}),
			s.Overflow(s.Clip),
		)

		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
			// Left sidebar navigation (Kero-style).
			ui.Column().Style(
				s.Width(164),
				s.Shrink(0),
				s.Height(s.Fill),
				s.Background(colSidebarBG),
				s.BorderWidth(0, 1, 0, 0),
				s.BorderColor(colDivider),
				s.Padding(14, 10),
				s.Gap(10),
			).Children(func() {
				ui.Text(a.trFn("settings.title")).Style(
					s.FontSize(13),
					s.FontWeight(s.Semibold),
					s.TextColor(colTextMuted),
					s.PaddingLeft(8),
				)
				ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
					a.settingsNavItem("general", "settings.general", icSettings)
					a.settingsNavItem("appearance", "settings.appearance", icPalette)
					a.settingsNavItem("cli", "settings.cli", icTerminal)
				})
			})

			// Right content column.
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Background(colCardBG)).Children(func() {
				// Page title header + close button.
				ui.Row().Style(
					s.Width(s.Fill),
					s.Height(46),
					s.Shrink(0),
					s.Padding(0, 14, 0, 20),
					s.Align(s.Center),
					s.BorderWidth(0, 0, 1, 0),
					s.BorderColor(colDivider),
				).Children(func() {
					ui.Text(func() string {
						switch a.settingsTab.Get() {
						case "appearance":
							return a.tr("settings.appearance")
						case "cli":
							return a.tr("settings.cli")
						default:
							return a.tr("settings.general")
						}
					}).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText))
					ui.Spacer()
					iconButton(icClose, 15, a.trFn("common.close"), stIconBtnSm, func() { a.settingsOpen.Set(false) })
				})

				// Scrollable page body.
				ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(16, 20), s.Gap(12)).Children(func() {
						ui.Show(
							func() bool { return a.settingsTab.Get() == "general" },
							func() { a.settingsGeneralPage() },
						)
						ui.Show(
							func() bool { return a.settingsTab.Get() == "appearance" },
							func() { a.settingsAppearancePage() },
						)
						ui.Show(
							func() bool { return a.settingsTab.Get() == "cli" },
							func() { a.settingsCLIPage() },
						)
						errorBanner(a.settingsError)
					})
				})
			})
		})
	})
}

func (a *appModel) settingsNavItem(id, labelKey string, icon *ui.SVG) {
	selected := ui.NewMemo(func() bool { return a.settingsTab.Get() == id })
	ui.ButtonBase().Style(
		s.Width(s.Fill),
		s.Height(32),
		s.Padding(0, 10),
		s.Radius(7),
		s.Align(s.Center),
		s.Justify(s.Start),
		s.Gap(8),
		s.Cursor(s.CursorPointer),
		s.BorderWidth(1),
		s.Dynamic(func() s.Attr {
			if selected.Get() {
				return s.Of(
					s.Background(colRowSelected),
					s.BorderColor(colRowSelBorder),
					s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: colRowSelShadow}),
					s.TextColor(colText),
				)
			}
			return s.Of(
				s.Background(colTransparent),
				s.BorderColor(colTransparent),
				s.TextColor(colTextMuted),
				s.Hover(s.Background(colRowHover), s.TextColor(colText)),
			)
		}),
	).Label(a.trFn(labelKey)).OnClick(func() { a.settingsTab.Set(id) }).Children(func() {
		ui.Icon(icon).Style(
			s.Size(15, 15),
			s.Shrink(0),
			s.TextColor(func() s.Color {
				if selected.Get() {
					return colAccent
				}
				return colTextMuted
			}),
		)
		ui.Text(a.trFn(labelKey)).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.SingleLine(true))
	})
}

func (a *appModel) settingsGeneralPage() {
	// Default local directory (saves immediately on pick, Enter, or blur).
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(12, 14),
		s.Radius(10),
		s.Background(colPaneSubtle),
		s.BorderWidth(1),
		s.BorderColor(colDivider),
		s.Gap(8),
	).Children(func() {
		ui.Text(a.trFn("settings.defaultLocalDir")).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(colText))
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			in := ui.TextInputBase(a.settingsLocalDir).
				Placeholder("~").
				OnSubmit(func() { a.applySettingsLocalDir(a.settingsLocalDir.Peek()) })
			in.Style(stFieldInput, s.Grow(1), s.MinWidth(0), s.Font(colMonoFont), s.FontSize(12)).
				OnFocus(func(focused bool) {
					if !focused {
						a.applySettingsLocalDir(a.settingsLocalDir.Peek())
					}
				})

			ui.ButtonBase().Style(stSecondaryBtn, s.Shrink(0)).
				Label(a.trFn("common.choose")).
				OnClick(a.pickSettingsDefaultLocalDir).
				Children(func() {
					ui.Icon(icFolderOpen).Style(s.Size(14, 14))
					ui.Text(a.trFn("common.choose"))
				})
		})
	})

	// Single-row Software Update:
	// - Idle:   "当前版本 vX.Y.Z"          [检查更新]
	// - Update: "检测到新版本 vA.B.C"      [立即更新] [×]
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(12, 14),
		s.Radius(10),
		s.Background(colPaneSubtle),
		s.BorderWidth(1),
		s.BorderColor(colDivider),
		s.Align(s.Center),
		s.Gap(8),
	).Children(func() {
		ui.Text(func() string {
			r := a.updateResult.Get()
			if r.HasUpdate {
				return a.trf("settings.newVersion", r.LatestVersion)
			}
			return a.trf("settings.currentVersion", appVersion)
		}).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(colText), s.Grow(1), s.MinWidth(0), s.SingleLine(true))

		ui.Show(
			func() bool { return a.updateResult.Get().HasUpdate },
			func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Shrink(0)).Children(func() {
					ui.ButtonBase().Style(stPrimaryBtn, s.Height(28), s.Padding(0, 12), s.FontSize(12), s.Shrink(0)).
						Disabled(a.updateInstalling).
						Label(a.trFn("settings.updateNow")).
						OnClick(a.installUpdateAndRestart).
						Children(func() {
							ui.Show(a.updateInstalling, func() {
								pixelSpinner(3.5)
							})
							ui.Text(func() string {
								if a.updateInstalling.Get() {
									if pct := a.updateProgress.Get(); pct > 0 {
										return a.trf("settings.updatingPct", pct)
									}
									return a.tr("settings.updating")
								}
								return a.tr("settings.updateNow")
							})
						})

					ui.Show(func() bool { return !a.updateInstalling.Get() }, func() {
						iconButton(icClose, 13, a.trFn("settings.dismissUpdate"), stIconBtnSm, a.dismissUpdatePrompt)
					})
				})
			},
			func() {
				ui.ButtonBase().Style(stSecondaryBtn, s.Height(28), s.Padding(0, 11), s.FontSize(12), s.Shrink(0)).
					Disabled(a.updateChecking).
					Label(a.trFn("settings.checkUpdate")).
					OnClick(a.checkUpdates).
					Children(func() {
						ui.Show(a.updateChecking, func() {
							pixelSpinner(3.5)
						})
						ui.Text(func() string {
							if a.updateChecking.Get() {
								return a.tr("settings.checking")
							}
							return a.tr("settings.checkUpdate")
						})
					})
			},
		)
	})
}

func (a *appModel) settingsAppearancePage() {
	// Theme + Language card.
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(12, 14),
		s.Radius(10),
		s.Background(colPaneSubtle),
		s.BorderWidth(1),
		s.BorderColor(colDivider),
		s.Gap(10),
	).Children(func() {
		// Theme segmented row: System / Dark / Light.
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Text(a.trFn("settings.theme")).Style(s.FontSize(12.5), s.TextColor(colTextMuted), s.Shrink(0))
			ui.Spacer()
			ui.Row().Style(
				s.Padding(3),
				s.Radius(8),
				s.Background(colChipBG),
				s.Gap(2),
				s.Shrink(0),
			).Children(func() {
				a.themeSegBtn("system", "settings.themeSystem")
				a.themeSegBtn("dark", "settings.themeDark")
				a.themeSegBtn("light", "settings.themeLight")
			})
		})

		// Language borderless pop-up dropdown (Kero-style).
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Text(a.trFn("settings.language")).Style(s.FontSize(12.5), s.TextColor(colTextMuted), s.Shrink(0))
			ui.Spacer()
			langLabel := func(code string) string {
				switch code {
				case "zh-TW":
					return "繁體中文"
				case "en":
					return "English"
				default:
					return "简体中文"
				}
			}
			langMenuOpen := ui.NewSignal(false)
			ui.ButtonBase().Group().Style(
				s.Height(28),
				s.Padding(0, 3, 0, 10),
				s.Gap(6),
				s.Radius(14),
				s.Align(s.Center),
				s.Cursor(s.CursorPointer),
				s.Dynamic(func() s.Attr {
					if langMenuOpen.Get() {
						return s.Background(colRowPressed)
					}
					return s.Of(
						s.Background(colTransparent),
						s.Hover(s.Background(colRowHover)),
						s.Pressed(s.Background(colRowPressed)),
					)
				}),
			).
				Label(a.trFn("settings.language")).
				PopoverMenuButton(func(m *ui.Menu) {
					cur := a.language.Peek()
					for _, code := range []string{"zh-CN", "zh-TW", "en"} {
						c := code
						m.Item(langLabel(c)).Checked(cur == c).OnClick(func() {
							a.language.Set(c)
						})
					}
				}, ui.PopoverMenuButtonOptions{
					Placement: ui.Placement{Align: s.End, Offset: 4},
					Open:      langMenuOpen,
				}).
				Children(func() {
					ui.Text(func() string { return langLabel(a.language.Get()) }).Style(
						s.FontSize(12.5),
						s.TextColor(colText),
						s.SingleLine(true),
					)
					ui.Box().Style(
						s.Size(22, 22),
						s.Radius(11),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Shrink(0),
						s.Dynamic(func() s.Attr {
							if langMenuOpen.Get() {
								return s.Background(colTransparent)
							}
							return s.Of(
								s.Background(colChipBG),
								s.GroupHover(s.Background(colTransparent)),
							)
						}),
					).Children(func() {
						ui.Icon(icChevronsUpDown).Style(s.Size(13, 13), s.TextColor(colTextMuted))
					})
				})
		})
	})

	// App Icon selector card: Default vs Dot Matrix.
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(12, 14),
		s.Radius(10),
		s.Background(colPaneSubtle),
		s.BorderWidth(1),
		s.BorderColor(colDivider),
		s.Gap(10),
	).Children(func() {
		ui.Text(a.trFn("settings.appIcon")).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(colText))
		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			a.iconOptionCard("default", "settings.iconDefault", getLogoPreviewDefault())
			a.iconOptionCard("dotmatrix", "settings.iconDotMatrix", getLogoPreviewDotMatrix())
		})
	})
}

func (a *appModel) settingsCLIPage() {
	// Install card: macOS/Linux shows single `gink` row; Windows separates PowerShell/CMD & WSL.
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(12, 14),
		s.Radius(10),
		s.Background(colPaneSubtle),
		s.BorderWidth(1),
		s.BorderColor(colDivider),
		s.Gap(10),
	).Children(func() {
		// Primary host CLI row (gink on macOS/Linux, PowerShell / CMD on Windows).
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(func() string {
					if a.cliStatus.Get().OS == "windows" {
						return a.tr("cli.winShell")
					}
					return "gink"
				}).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(colText), s.SingleLine(true))
				ui.Text(func() string {
					st := a.cliStatus.Get()
					if st.PrimaryInstalled && st.PrimaryPath != "" {
						return st.PrimaryPath
					}
					return a.tr("cli.notInstalled")
				}).TruncateStart().Style(s.FontSize(11), s.Font(colMonoFont), s.TextColor(colTextFaint), s.SingleLine(true))
			})
			ui.ButtonBase().Style(
				s.Height(28),
				s.Padding(0, 12),
				s.Radius(7),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.FontSize(12),
				s.FontWeight(s.Medium),
				s.Cursor(s.CursorPointer),
				s.Shrink(0),
				s.Dynamic(func() s.Attr {
					if a.cliStatus.Get().PrimaryInstalled {
						return s.Of(
							s.Background(colControlBG),
							s.BorderWidth(1),
							s.BorderColor(colControlBorder),
							s.TextColor(colText),
							s.Hover(s.Background(colControlHover)),
						)
					}
					return s.Of(
						s.Background(colAccent),
						s.TextColor(colWhite),
						s.Hover(s.Opacity(0.9)),
					)
				}),
			).
				Disabled(a.cliBusy).
				Label(func() string {
					if a.cliStatus.Get().PrimaryInstalled {
						return a.tr("cli.uninstall")
					}
					return a.tr("cli.install")
				}).
				OnClick(a.togglePrimaryCLI).
				Children(func() {
					ui.Text(func() string {
						if a.cliStatus.Get().PrimaryInstalled {
							return a.tr("cli.uninstall")
						}
						return a.tr("cli.install")
					})
				})
		})

		// Windows-only WSL install row.
		ui.Show(func() bool { return a.cliStatus.Get().OS == "windows" }, func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colDivider))
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Text(a.trFn("cli.wsl")).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(colText))
						ui.Show(func() bool { return len(a.cliStatus.Get().WSLDistros) > 0 }, func() {
							distroMenuOpen := ui.NewSignal(false)
							ui.ButtonBase().Style(
								s.Height(22),
								s.Padding(0, 6),
								s.Radius(11),
								s.Gap(3),
								s.Align(s.Center),
								s.Cursor(s.CursorPointer),
								s.Background(colChipBG),
								s.Hover(s.Background(colRowHover)),
							).
								Label("WSL").
								PopoverMenuButton(func(m *ui.Menu) {
									cur := a.cliWSLDistro.Peek()
									for _, d := range a.cliStatus.Peek().WSLDistros {
										name := d.Name
										m.Item(name).Checked(cur == name).OnClick(func() {
											a.cliWSLDistro.Set(name)
										})
									}
								}, ui.PopoverMenuButtonOptions{
									Placement: ui.Placement{Align: s.Start, Offset: 4},
									Open:      distroMenuOpen,
								}).
								Children(func() {
									ui.Text(a.cliWSLDistro).Style(s.FontSize(11), s.Font(colMonoFont), s.TextColor(colTextMuted))
									ui.Icon(icChevronsUpDown).Style(s.Size(11, 11), s.TextColor(colTextFaint))
								})
						})
					})
					ui.Text(func() string {
						st := a.cliStatus.Get()
						if !st.WSLAvailable {
							return a.tr("cli.noWSL")
						}
						cur := a.cliWSLDistro.Get()
						for _, d := range st.WSLDistros {
							if d.Name == cur {
								if d.Installed {
									return d.Path
								}
								return a.tr("cli.notInstalled")
							}
						}
						return a.tr("cli.notInstalled")
					}).TruncateStart().Style(s.FontSize(11), s.Font(colMonoFont), s.TextColor(colTextFaint), s.SingleLine(true))
				})

				ui.Show(func() bool { return a.cliStatus.Get().WSLAvailable }, func() {
					wslInstalled := ui.NewMemo(func() bool {
						cur := a.cliWSLDistro.Get()
						for _, d := range a.cliStatus.Get().WSLDistros {
							if d.Name == cur {
								return d.Installed
							}
						}
						return false
					})
					ui.ButtonBase().Style(
						s.Height(28),
						s.Padding(0, 12),
						s.Radius(7),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.FontSize(12),
						s.FontWeight(s.Medium),
						s.Cursor(s.CursorPointer),
						s.Shrink(0),
						s.Dynamic(func() s.Attr {
							if wslInstalled.Get() {
								return s.Of(
									s.Background(colControlBG),
									s.BorderWidth(1),
									s.BorderColor(colControlBorder),
									s.TextColor(colText),
									s.Hover(s.Background(colControlHover)),
								)
							}
							return s.Of(
								s.Background(colAccent),
								s.TextColor(colWhite),
								s.Hover(s.Opacity(0.9)),
							)
						}),
					).
						Disabled(a.cliBusy).
						Label(a.trFn("cli.wsl")).
						OnClick(func() { a.toggleWSLCLI(a.cliWSLDistro.Peek()) }).
						Children(func() {
							ui.Text(func() string {
								if wslInstalled.Get() {
									return a.tr("cli.uninstall")
								}
								return a.tr("cli.install")
							})
						})
				})
			})
		})
	})

	// Compact command reference card.
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(12, 14),
		s.Radius(10),
		s.Background(colPaneSubtle),
		s.BorderWidth(1),
		s.BorderColor(colDivider),
		s.Gap(6),
	).Children(func() {
		ui.Text(a.trFn("cli.usage")).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colTextMuted))
		a.cliUsageRow("gink .", "cli.usageLocal")
		a.cliUsageRow("gink . mini", "cli.usageMachine")
		a.cliUsageRow("gink . mini:~", "cli.usageFolder")
	})
}

func (a *appModel) cliUsageRow(cmd, descKey string) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Text(cmd).Style(
			s.Width(132),
			s.Shrink(0),
			s.Font(colMonoFont),
			s.FontSize(11.5),
			s.TextColor(colText),
			s.SingleLine(true),
		)
		ui.Text(a.trFn(descKey)).Style(s.FontSize(11.5), s.TextColor(colTextMuted), s.SingleLine(true))
	})
}

func (a *appModel) iconOptionCard(iconID, labelKey string, preview *ui.Bitmap) {
	selected := ui.NewMemo(func() bool { return a.appIcon.Get() == iconID })
	ui.ButtonBase().Style(
		s.Grow(1),
		s.Basis(0),
		s.Padding(12, 10),
		s.Radius(10),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(8),
		s.Cursor(s.CursorPointer),
		s.BorderWidth(1.5),
		s.Dynamic(func() s.Attr {
			if selected.Get() {
				return s.Of(
					s.Background(colAccentSoft),
					s.BorderColor(colAccent),
				)
			}
			return s.Of(
				s.Background(colCardBG),
				s.BorderColor(colDivider),
				s.Hover(s.Background(colControlHover), s.BorderColor(colControlBorder)),
			)
		}),
	).Label(a.trFn(labelKey)).OnClick(func() { a.setAppIcon(iconID) }).Children(func() {
		ui.Column().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			if preview != nil {
				ui.Image(preview).Style(s.Size(52, 52))
			}
			ui.Text(a.trFn(labelKey)).Style(
				s.FontSize(12),
				s.FontWeight(s.Medium),
				s.TextColor(func() s.Color {
					if selected.Get() {
						return colAccent
					}
					return colText
				}),
			)
		})
	})
}

func (a *appModel) themeSegBtn(mode, labelKey string) {
	selected := ui.NewMemo(func() bool { return a.themeMode.Get() == mode })
	ui.ButtonBase().Style(
		s.Height(26),
		s.Padding(0, 10),
		s.Radius(6),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.FontSize(12),
		s.FontWeight(s.Medium),
		s.Cursor(s.CursorPointer),
		s.Dynamic(func() s.Attr {
			if selected.Get() {
				return s.Of(
					s.Background(colRowSelected),
					s.TextColor(colText),
					s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: colRowSelShadow}),
				)
			}
			return s.Of(
				s.Background(colTransparent),
				s.TextColor(colTextMuted),
				s.Hover(s.TextColor(colText)),
			)
		}),
	).Label(a.trFn(labelKey)).OnClick(func() { a.setThemeMode(mode) }).Children(func() {
		ui.Text(a.trFn(labelKey))
	})
}

func (a *appModel) renameModalView() {
	a.modalShell(a.renameModalOpen, 360, a.trFn("rename.title"), func() {
		a.formField("rename.label", true, func() {
			in := ui.TextInputBase(a.renameName).
				Placeholder(a.trFn("rename.placeholder")).
				OnSubmit(a.submitRename)
			in.Style(stFieldInput).AutoFocus()
		})
		errorBanner(a.renameError)
	}, func() {
		ui.ButtonBase().Style(stSecondaryBtn).Label(a.trFn("common.cancel")).
			OnClick(func() { a.renameModalOpen.Set(false) }).
			Children(func() { ui.Text(a.trFn("common.cancel")) })
		ui.ButtonBase().Style(stPrimaryBtn).Label(a.trFn("common.confirm")).
			OnClick(a.submitRename).
			Children(func() { ui.Text(a.trFn("common.confirm")) })
	})
}

func (a *appModel) mkdirModalView() {
	a.modalShell(a.mkdirModalOpen, 360, a.trFn("mkdir.title"), func() {
		a.formField("mkdir.label", true, func() {
			in := ui.TextInputBase(a.mkdirName).
				Placeholder(a.trFn("mkdir.placeholder")).
				OnSubmit(a.submitMkdir)
			in.Style(stFieldInput).AutoFocus()
		})
		errorBanner(a.mkdirError)
	}, func() {
		ui.ButtonBase().Style(stSecondaryBtn).Label(a.trFn("common.cancel")).
			OnClick(func() { a.mkdirModalOpen.Set(false) }).
			Children(func() { ui.Text(a.trFn("common.cancel")) })
		ui.ButtonBase().Style(stPrimaryBtn).Label(a.trFn("common.create")).
			OnClick(a.submitMkdir).
			Children(func() { ui.Text(a.trFn("common.create")) })
	})
}

func (a *appModel) zipModalView() {
	a.modalShell(a.zipModalOpen, 380, a.trFn("zip.title"), func() {
		a.formField("zip.label", true, func() {
			in := ui.TextInputBase(a.zipName).
				Placeholder(a.trFn("zip.placeholder")).
				OnSubmit(a.submitZip)
			in.Style(stFieldInput).AutoFocus()
		})
		errorBanner(a.zipError)
	}, func() {
		ui.ButtonBase().Style(stSecondaryBtn).
			Disabled(a.zipRunning).
			Label(a.trFn("common.cancel")).
			OnClick(func() { a.zipModalOpen.Set(false) }).
			Children(func() { ui.Text(a.trFn("common.cancel")) })
		ui.ButtonBase().Style(stPrimaryBtn).
			Disabled(a.zipRunning).
			Label(a.trFn("zip.submit")).
			OnClick(a.submitZip).
			Children(func() {
				ui.Show(a.zipRunning, func() {
					pixelSpinner(3.5)
				})
				ui.Text(func() string {
					if a.zipRunning.Get() {
						return a.tr("zip.zipping")
					}
					return a.tr("zip.submit")
				})
			})
	})
}

func (a *appModel) confirmModalView() {
	a.modalShell(a.confirmOpen, 380, func() string { return a.confirmTitle.Get() }, func() {
		ui.Text(a.confirmMessage).Style(s.FontSize(13), s.TextColor(colText))
	}, func() {
		ui.ButtonBase().Style(stSecondaryBtn).Label(a.trFn("common.cancel")).
			OnClick(func() { a.confirmOpen.Set(false) }).
			Children(func() { ui.Text(a.trFn("common.cancel")) })
		ui.ButtonBase().Style(
			stPrimaryBtn,
			s.Dynamic(func() s.Attr {
				if a.confirmDanger.Get() {
					return s.Background(colDanger)
				}
				return s.Background(colAccent)
			}),
		).Label(a.confirmBtnLabel).
			OnClick(a.runConfirmAction).
			Children(func() { ui.Text(a.confirmBtnLabel) })
	})
}

func errorBanner(errSig *ui.Signal[string]) {
	ui.Show(func() bool { return errSig.Get() != "" }, func() {
		ui.Box().Style(
			s.Width(s.Fill),
			s.Padding(7, 10),
			s.Radius(7),
			s.Background(colDangerSoft),
		).Children(func() {
			ui.Text(errSig).Style(s.FontSize(12), s.TextColor(colDanger))
		})
	})
}

func (a *appModel) fieldLabel(labelKey string, required bool) {
	ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
		ui.Text(a.trFn(labelKey)).Style(stFieldLabel)
		if required {
			ui.Text("*").Style(s.FontSize(12), s.TextColor(colDanger))
		}
	})
}

func (a *appModel) formField(labelKey string, required bool, body func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
		a.fieldLabel(labelKey, required)
		body()
	})
}
