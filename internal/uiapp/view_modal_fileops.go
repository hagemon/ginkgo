package uiapp

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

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
					pixelSpinnerOnAccent(3.5)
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
