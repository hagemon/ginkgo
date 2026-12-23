package uiapp

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo"

	"ginkgo/internal/ftpapp"
)

func (a *appModel) pickSettingsDefaultLocalDir() {
	a.mu.Lock()
	win := a.win
	a.mu.Unlock()
	initial := a.settingsLocalDir.Peek()
	if initial == "" {
		initial = a.defaultLocalDir.Peek()
	}
	go func() {
		picked, err := a.svc.PickLocalFolder(win, initial)
		if err != nil || picked == "" {
			return
		}
		a.post(func() {
			a.settingsLocalDir.Set(picked)
			a.applySettingsLocalDir(picked)
		})
	}()
}

func (a *appModel) pickSSHKeyFile() {
	a.mu.Lock()
	win := a.win
	a.mu.Unlock()
	initial := strings.TrimSpace(a.mfPrivateKey.Peek())
	if initial == "" {
		if home, err := os.UserHomeDir(); err == nil {
			sshDir := filepath.Join(home, ".ssh")
			if fi, err := os.Stat(sshDir); err == nil && fi.IsDir() {
				initial = sshDir
			} else {
				initial = home
			}
		}
	}
	go func() {
		picked, err := a.svc.PickLocalFile(win, initial)
		if err != nil || picked == "" {
			return
		}
		a.post(func() { a.mfPrivateKey.Set(picked) })
	}()
}

func (a *appModel) applySettingsLocalDir(dir string) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return
	}
	if dir == a.defaultLocalDir.Peek() {
		a.settingsError.Set("")
		return
	}
	a.settingsError.Set("")
	go func() {
		cfg, err := a.svc.SetDefaultLocalDir(dir)
		a.post(func() {
			if err != nil {
				a.settingsError.Set(err.Error())
				return
			}
			a.defaultLocalDir.Set(cfg.DefaultLocalDir)
			a.settingsLocalDir.Set(cfg.DefaultLocalDir)
			a.toast(a.trPeek("toast.defaultLocalUpdated"))
		})
	}()
}

func (a *appModel) openSettingsModal() {
	a.settingsLocalDir.Set(a.defaultLocalDir.Peek())
	a.settingsError.Set("")
	a.settingsOpen.Set(true)
	a.refreshCLIStatus()
}

func (a *appModel) refreshCLIStatus() {
	go func() {
		st := a.svc.GetCLIStatus()
		a.post(func() {
			a.cliStatus.Set(st)
			if cur := a.cliWSLDistro.Peek(); len(st.WSLDistros) > 0 {
				found := false
				for _, d := range st.WSLDistros {
					if d.Name == cur {
						found = true
						break
					}
				}
				if !found {
					a.cliWSLDistro.Set(st.WSLDistros[0].Name)
				}
			}
		})
	}()
}

func (a *appModel) togglePrimaryCLI() {
	if a.cliBusy.Peek() {
		return
	}
	installed := a.cliStatus.Peek().PrimaryInstalled
	a.cliBusy.Set(true)
	a.settingsError.Set("")
	go func() {
		var err error
		if installed {
			err = a.svc.UninstallCLI()
		} else {
			_, err = a.svc.InstallCLI()
		}
		st := a.svc.GetCLIStatus()
		a.post(func() {
			a.cliBusy.Set(false)
			a.cliStatus.Set(st)
			if err != nil {
				a.settingsError.Set(err.Error())
				return
			}
			if installed {
				a.toast(a.trPeek("toast.cliUninstalled"))
			} else {
				a.toast(a.trPeek("toast.cliInstalled"))
			}
		})
	}()
}

func (a *appModel) toggleWSLCLI(distro string) {
	if a.cliBusy.Peek() || distro == "" {
		return
	}
	var installed bool
	for _, d := range a.cliStatus.Peek().WSLDistros {
		if d.Name == distro {
			installed = d.Installed
			break
		}
	}
	a.cliBusy.Set(true)
	a.settingsError.Set("")
	go func() {
		var err error
		if installed {
			err = a.svc.UninstallWSLCLI(distro)
		} else {
			_, err = a.svc.InstallWSLCLI(distro)
		}
		st := a.svc.GetCLIStatus()
		a.post(func() {
			a.cliBusy.Set(false)
			a.cliStatus.Set(st)
			if err != nil {
				a.settingsError.Set(err.Error())
				return
			}
			if installed {
				a.toast(a.trPeek("toast.cliUninstalled"))
			} else {
				a.toast(a.trPeek("toast.cliInstalled"))
			}
		})
	}()
}

func (a *appModel) applyCLIOpenTarget(target ftpapp.CLIOpenTarget) {
	a.post(func() {
		if target.LocalPath != "" {
			a.loadLocal(target.LocalPath)
		}
		if target.MachineID != "" {
			for _, m := range a.machines.Peek() {
				if m.ID != target.MachineID {
					continue
				}
				var folder ftpapp.PresetFolder
				found := false
				for _, f := range m.Folders {
					if f.ID == target.FolderID {
						folder = f
						found = true
						break
					}
				}
				if !found && len(m.Folders) > 0 {
					folder = m.Folders[0]
					found = true
				}
				if found {
					a.selectFolder(m, folder)
				}
				break
			}
		}
		a.mu.Lock()
		win := a.win
		a.mu.Unlock()
		if win != nil {
			win.Show()
			win.Focus()
		}
	})
}

func (a *appModel) checkUpdates() {
	if a.updateChecking.Peek() || a.updateInstalling.Peek() {
		return
	}
	a.updateChecking.Set(true)
	go func() {
		res := a.svc.CheckForUpdates(context.Background(), appVersion)
		a.post(func() {
			a.updateChecking.Set(false)
			a.updateResult.Set(res)
			switch {
			case res.Error != "":
				a.toast(a.trfPeek("settings.updateFail", res.Error))
			case res.HasUpdate:
				a.toast(a.trfPeek("settings.newVersion", res.LatestVersion))
			default:
				a.toast(a.trfPeek("settings.latest", appVersion))
			}
		})
	}()
}

func (a *appModel) dismissUpdatePrompt() {
	if a.updateInstalling.Peek() {
		return
	}
	a.settingsError.Set("")
	a.updateResult.Set(ftpapp.UpdateCheckResult{
		CurrentVersion: appVersion,
		LatestVersion:  appVersion,
	})
}

func (a *appModel) installUpdateAndRestart() {
	if a.updateInstalling.Peek() {
		return
	}
	res := a.updateResult.Peek()
	if res.DownloadURL == "" {
		if res.ReleaseURL != "" {
			a.openURL(res.ReleaseURL)
		}
		return
	}
	a.updateInstalling.Set(true)
	a.updateProgress.Set(0)
	a.settingsError.Set("")

	go func() {
		err := a.svc.ApplyUpdateAndRelaunch(context.Background(), res.DownloadURL, res.AssetName, func(downloaded, total int64) {
			if total > 0 {
				pct := int(downloaded * 100 / total)
				if pct > 100 {
					pct = 100
				}
				a.post(func() { a.updateProgress.Set(pct) })
			}
		})
		a.post(func() {
			if err != nil {
				a.updateInstalling.Set(false)
				a.settingsError.Set(err.Error())
				a.toast(a.trfPeek("settings.updateFail", err.Error()))
				return
			}
			mygo.App.Quit()
		})
	}()
}

// --- Machine & Preset Folder Modals ---

func (a *appModel) openAddMachineModal() {
	a.machineModalEditID.Set("")
	a.mfAlias.Set("")
	a.mfFolderName.Set("")
	a.mfDefaultDir.Set("~")
	a.mfProtocolIdx.Set(0)
	a.mfHost.Set("")
	a.mfPort.Set("21")
	a.mfPortTouched = false
	a.mfUsername.Set("")
	a.mfPassword.Set("")
	a.mfPrivateKey.Set("")
	a.mfError.Set("")
	a.mfTesting.Set(false)
	a.mfTestOK.Set(false)
	a.mfTestMsg.Set("")
	a.machineModalOpen.Set(true)
}

func (a *appModel) openEditMachineModal(m ftpapp.Machine) {
	a.machineModalEditID.Set(m.ID)
	a.mfAlias.Set(m.Alias)
	a.mfFolderName.Set("")
	a.mfDefaultDir.Set("~")
	idx := 0
	if m.Protocol == ftpapp.ProtocolFTPS {
		idx = 1
	} else if m.Protocol == ftpapp.ProtocolSFTP {
		idx = 2
	}
	a.mfProtocolIdx.Set(idx)
	a.mfHost.Set(m.Host)
	a.mfPort.Set(strconv.Itoa(m.Port))
	a.mfPortTouched = true
	a.mfUsername.Set(m.Username)
	a.mfPassword.Set(m.Password)
	a.mfPrivateKey.Set(m.PrivateKey)
	a.mfError.Set("")
	a.mfTesting.Set(false)
	a.mfTestOK.Set(false)
	a.mfTestMsg.Set("")
	a.machineModalOpen.Set(true)
}

func (a *appModel) testMachineConnection() {
	if a.mfTesting.Peek() {
		return
	}
	host := strings.TrimSpace(a.mfHost.Peek())
	if host == "" {
		a.mfError.Set(a.trPeek("machine.errHostFirst"))
		a.mfTestMsg.Set("")
		return
	}
	protos := []ftpapp.Protocol{ftpapp.ProtocolFTP, ftpapp.ProtocolFTPS, ftpapp.ProtocolSFTP}
	protoIdx := a.mfProtocolIdx.Peek()
	if protoIdx < 0 || protoIdx >= len(protos) {
		protoIdx = 0
	}
	proto := protos[protoIdx]
	port, _ := strconv.Atoi(strings.TrimSpace(a.mfPort.Peek()))
	if port <= 0 {
		if proto == ftpapp.ProtocolSFTP {
			port = 22
		} else {
			port = 21
		}
	}
	defaultDir := strings.TrimSpace(a.mfDefaultDir.Peek())
	if defaultDir == "" {
		defaultDir = "~"
	}

	req := ftpapp.TestConnectionRequest{
		Protocol:   proto,
		Host:       host,
		Port:       port,
		Username:   strings.TrimSpace(a.mfUsername.Peek()),
		Password:   a.mfPassword.Peek(),
		PrivateKey: strings.TrimSpace(a.mfPrivateKey.Peek()),
		DefaultDir: defaultDir,
	}
	a.mfError.Set("")
	a.mfTestMsg.Set("")
	a.mfTestOK.Set(false)
	a.mfTesting.Set(true)

	go func() {
		resolved, err := a.svc.TestConnection(context.Background(), req)
		a.post(func() {
			a.mfTesting.Set(false)
			if err != nil {
				a.mfTestOK.Set(false)
				a.mfTestMsg.Set(a.trfPeek("machine.testFail", err.Error()))
				return
			}
			a.mfTestOK.Set(true)
			a.mfTestMsg.Set(a.trfPeek("machine.testOK", resolved))
		})
	}()
}

func (a *appModel) submitMachineModal() {
	alias := strings.TrimSpace(a.mfAlias.Peek())
	host := strings.TrimSpace(a.mfHost.Peek())
	if alias == "" {
		a.mfError.Set(a.trPeek("machine.errAlias"))
		return
	}
	editID := a.machineModalEditID.Peek()
	var folderName, defaultDir string
	if editID == "" {
		folderName = strings.TrimSpace(a.mfFolderName.Peek())
		if folderName == "" {
			a.mfError.Set(a.trPeek("machine.errFolderName"))
			return
		}
		defaultDir = strings.TrimSpace(a.mfDefaultDir.Peek())
		if defaultDir == "" {
			a.mfError.Set(a.trPeek("machine.errDefaultDir"))
			return
		}
	}
	if host == "" {
		a.mfError.Set(a.trPeek("machine.errHost"))
		return
	}
	protos := []ftpapp.Protocol{ftpapp.ProtocolFTP, ftpapp.ProtocolFTPS, ftpapp.ProtocolSFTP}
	protoIdx := a.mfProtocolIdx.Peek()
	if protoIdx < 0 || protoIdx >= len(protos) {
		protoIdx = 0
	}
	proto := protos[protoIdx]
	port, _ := strconv.Atoi(strings.TrimSpace(a.mfPort.Peek()))
	if port <= 0 {
		if proto == ftpapp.ProtocolSFTP {
			port = 22
		} else {
			port = 21
		}
	}

	if editID == "" {
		req := ftpapp.AddMachineRequest{
			Alias:      alias,
			Protocol:   proto,
			Host:       host,
			Port:       port,
			Username:   strings.TrimSpace(a.mfUsername.Peek()),
			Password:   a.mfPassword.Peek(),
			PrivateKey: strings.TrimSpace(a.mfPrivateKey.Peek()),
			DefaultDir: defaultDir,
			FolderName: folderName,
		}
		go func() {
			created, err := a.svc.AddMachine(req)
			a.post(func() {
				if err != nil {
					a.mfError.Set(err.Error())
					return
				}
				cur := slices.Clone(a.machines.Peek())
				merged := false
				for i := range cur {
					if cur[i].ID == created.ID {
						cur[i] = created
						merged = true
						break
					}
				}
				if !merged {
					cur = append(cur, created)
				}
				a.machines.Set(cur)
				a.machineModalOpen.Set(false)
				if merged {
					a.toast(a.trPeek("toast.addedFolder"))
				} else {
					a.toast(a.trfPeek("toast.addedItem", created.Alias))
				}
			})
		}()
		return
	}

	req := ftpapp.UpdateMachineRequest{
		ID:         editID,
		Alias:      alias,
		Protocol:   proto,
		Host:       host,
		Port:       port,
		Username:   strings.TrimSpace(a.mfUsername.Peek()),
		Password:   a.mfPassword.Peek(),
		PrivateKey: strings.TrimSpace(a.mfPrivateKey.Peek()),
	}
	go func() {
		updated, err := a.svc.UpdateMachine(req)
		a.post(func() {
			if err != nil {
				a.mfError.Set(err.Error())
				return
			}
			a.replaceMachine(updated)
			a.machineModalOpen.Set(false)
			a.toast(a.trfPeek("toast.updatedItem", updated.Alias))
		})
	}()
}

func (a *appModel) openAddFolderModal(m ftpapp.Machine, initialPath string) {
	a.folderModalMachineID.Set(m.ID)
	a.folderModalAlias.Set(m.Alias)
	if strings.TrimSpace(initialPath) == "" {
		initialPath = "/"
	}
	a.ffPath.Set(initialPath)
	a.ffName.Set("")
	a.ffError.Set("")
	a.folderModalOpen.Set(true)
}

func (a *appModel) submitFolderModal() {
	dir := strings.TrimSpace(a.ffPath.Peek())
	if dir == "" {
		a.ffError.Set(a.trPeek("folder.errPath"))
		return
	}
	name := strings.TrimSpace(a.ffName.Peek())
	if name == "" {
		a.ffError.Set(a.trPeek("folder.errName"))
		return
	}
	mid := a.folderModalMachineID.Peek()
	go func() {
		updated, err := a.svc.AddPresetFolder(mid, name, dir)
		a.post(func() {
			if err != nil {
				a.ffError.Set(err.Error())
				return
			}
			a.replaceMachine(updated)
			a.folderModalOpen.Set(false)
			a.toast(a.trPeek("toast.addedFolder"))
		})
	}()
}
