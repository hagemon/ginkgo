package uiapp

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
