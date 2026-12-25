package uiapp

import (
	"context"
	"maps"
	"slices"
	"strings"

	"ginkgo/internal/ftpapp"
	"ginkgo/internal/platform"
)

func (a *appModel) remoteConnectedPeek() bool {
	sid := a.activeSessionID.Peek()
	if sid == "" {
		return false
	}
	c, ok := a.connections.Peek()[sid]
	return ok && c.Status == ftpapp.StatusConnected
}

func (a *appModel) remoteConnected() bool {
	sid := a.activeSessionID.Get()
	if sid == "" {
		return false
	}
	c, ok := a.connections.Get()[sid]
	return ok && c.Status == ftpapp.StatusConnected
}

func (a *appModel) machineHasConnection(machineID string) bool {
	for _, st := range a.connections.Get() {
		if st.MachineID == machineID && st.Status == ftpapp.StatusConnected {
			return true
		}
	}
	return false
}

func (a *appModel) machineHasConnectionPeek(machineID string) bool {
	for _, st := range a.connections.Peek() {
		if st.MachineID == machineID && st.Status == ftpapp.StatusConnected {
			return true
		}
	}
	return false
}

func (a *appModel) machineHasDisconnectablePeek(machineID string) bool {
	for _, st := range a.connections.Peek() {
		if st.MachineID == machineID && (st.Status == ftpapp.StatusConnected || st.Status == ftpapp.StatusLost) {
			return true
		}
	}
	return false
}

func (a *appModel) activeMachine() (ftpapp.Machine, bool) {
	id := a.activeMachineID.Get()
	if id == "" {
		return ftpapp.Machine{}, false
	}
	for _, m := range a.machines.Get() {
		if m.ID == id {
			return m, true
		}
	}
	return ftpapp.Machine{}, false
}

func (a *appModel) isSessionTracked(sessionID string) bool {
	if sessionID == "" {
		return false
	}
	_, ok := a.sessionLocalDirs[sessionID]
	return ok
}

// switchSessionLocalDir persists the outgoing session's local directory and either
// restores the target session's paired local directory (for an existing session) or
// inherits the current local directory (for a brand-new session).
func (a *appModel) switchSessionLocalDir(prevSID, nextSID string) {
	curLocal := strings.TrimSpace(a.local.path.Peek())
	if prevSID != "" && prevSID != nextSID && curLocal != "" && a.isSessionTracked(prevSID) {
		a.sessionLocalDirs[prevSID] = curLocal
	}
	if nextSID == "" {
		return
	}
	st, hasConn := a.connections.Peek()[nextSID]
	isExisting := hasConn && (st.Status == ftpapp.StatusConnected || st.Status == ftpapp.StatusLost || st.Status == ftpapp.StatusConnecting)
	if isExisting {
		if savedLocal, ok := a.sessionLocalDirs[nextSID]; ok && savedLocal != "" {
			if savedLocal != curLocal {
				a.loadLocal(savedLocal)
			}
			return
		}
	}
	if curLocal != "" {
		a.sessionLocalDirs[nextSID] = curLocal
	}
}

func (a *appModel) clearSessionLocalDir(sessionID string) {
	delete(a.sessionLocalDirs, sessionID)
}

func (a *appModel) clearMachineSessionLocalDirs(machineID string) {
	for _, m := range a.machines.Peek() {
		if m.ID == machineID {
			for _, f := range m.Folders {
				delete(a.sessionLocalDirs, f.ID)
			}
			break
		}
	}
	for sid, st := range a.connections.Peek() {
		if st.MachineID == machineID {
			delete(a.sessionLocalDirs, sid)
		}
	}
}

func (a *appModel) selectFolder(machine ftpapp.Machine, folder ftpapp.PresetFolder) {
	prevSID := a.activeSessionID.Peek()
	a.activeMachineID.Set(machine.ID)
	a.activeSessionID.Set(folder.ID)
	a.switchSessionLocalDir(prevSID, folder.ID)
	nextFolders := maps.Clone(a.activeFolderByMachine.Peek())
	if nextFolders == nil {
		nextFolders = map[string]string{}
	}
	nextFolders[machine.ID] = folder.ID
	a.activeFolderByMachine.Set(nextFolders)
	a.activePane.Set(sideRemote)
	a.remote.loading.Set(true)
	a.remote.errText.Set("")

	// If this folder session is already connected or lost, resume the user's last visited path; else open the preset path.
	targetPath := folder.Path
	if st, ok := a.connections.Peek()[folder.ID]; ok &&
		(st.Status == ftpapp.StatusConnected || st.Status == ftpapp.StatusLost) &&
		st.CurrentPath != "" {
		targetPath = st.CurrentPath
	}

	go func() {
		res, err := a.svc.ConnectSession(context.Background(), machine.ID, folder.ID, targetPath)
		a.post(func() {
			if err != nil {
				st := a.connections.Peek()[folder.ID]
				if st.Status != ftpapp.StatusConnected && st.Status != ftpapp.StatusLost {
					a.clearSessionLocalDir(folder.ID)
				}
			}
			if a.activeSessionID.Peek() != folder.ID {
				return
			}
			a.remote.loading.Set(false)
			if err != nil {
				a.remote.errText.Set(err.Error())
				a.toast(a.trfPeek("toast.connectFail", machine.Alias, err.Error()))
				if res.Listing.Path != "" {
					a.applyRemoteListing(folder.ID, res.Listing)
				}
				return
			}
			a.applyRemoteListing(folder.ID, res.Listing)
		})
	}()
}

// reconnectActiveSession reconnects the active remote session to the user's
// final stayed directory rather than resetting to the sidebar preset folder path.
func (a *appModel) reconnectActiveSession() {
	sid := a.activeSessionID.Peek()
	mid := a.activeMachineID.Peek()
	if sid == "" || mid == "" {
		return
	}
	var machine ftpapp.Machine
	var found bool
	for _, m := range a.machines.Peek() {
		if m.ID == mid {
			machine = m
			found = true
			break
		}
	}
	if !found {
		return
	}

	targetPath := ""
	if a.remoteLoadedSession.Peek() == sid {
		targetPath = strings.TrimSpace(a.remote.path.Peek())
	}
	if targetPath == "" {
		if st, ok := a.connections.Peek()[sid]; ok && st.CurrentPath != "" {
			targetPath = st.CurrentPath
		}
	}
	if targetPath == "" {
		for _, f := range machine.Folders {
			if f.ID == sid {
				targetPath = f.Path
				break
			}
		}
	}

	a.remote.loading.Set(true)
	a.remote.errText.Set("")
	go func() {
		res, err := a.svc.ConnectSession(context.Background(), mid, sid, targetPath)
		a.post(func() {
			if a.activeSessionID.Peek() != sid {
				return
			}
			a.remote.loading.Set(false)
			if err != nil {
				a.toast(a.trfPeek("toast.connectFail", machine.Alias, err.Error()))
				if res.Listing.Path != "" {
					a.applyRemoteListing(sid, res.Listing)
				}
				return
			}
			a.applyRemoteListing(sid, res.Listing)
			a.toast(a.trPeek("toast.reconnected"))
		})
	}()
}

func (a *appModel) loadRemote(sessionID, dir string) {
	a.remote.loading.Set(true)
	a.remote.errText.Set("")
	go func() {
		res, err := a.svc.ListRemote(context.Background(), sessionID, dir)
		a.post(func() {
			if a.activeSessionID.Peek() != sessionID {
				return
			}
			a.remote.loading.Set(false)
			if err != nil {
				a.remote.errText.Set(err.Error())
				return
			}
			a.applyRemoteListing(sessionID, res)
		})
	}()
}

func (a *appModel) applyRemoteListing(sessionID string, res ftpapp.ListResult) {
	a.remoteLoadedSession.Set(sessionID)
	a.remote.applyListing(res)
	if res.HighlightPath != "" {
		a.scheduleScrollTo(a.remote, res.HighlightPath)
	}
}

func (a *appModel) disconnectSession(sessionID string) {
	a.clearSessionLocalDir(sessionID)
	go func() {
		_ = a.svc.DisconnectSession(sessionID)
		a.post(func() {
			a.clearSessionLocalDir(sessionID)
			if a.activeSessionID.Peek() == sessionID {
				a.remoteLoadedSession.Set("")
				a.remote.path.Set("")
				a.remote.parentPath.Set("")
				a.remote.draftPath.Set("")
				a.remote.entries.Set([]ftpapp.FileEntry{})
				a.remote.errText.Set("")
			}
			a.toast(a.trPeek("toast.disconnected"))
		})
	}()
}

func (a *appModel) disconnectMachine(machineID string) {
	a.clearMachineSessionLocalDirs(machineID)
	go func() {
		_ = a.svc.DisconnectMachine(machineID)
		a.post(func() {
			a.clearMachineSessionLocalDirs(machineID)
			if a.activeMachineID.Peek() == machineID {
				a.remoteLoadedSession.Set("")
				a.remote.path.Set("")
				a.remote.parentPath.Set("")
				a.remote.draftPath.Set("")
				a.remote.entries.Set([]ftpapp.FileEntry{})
				a.remote.errText.Set("")
			}
			a.toast(a.trPeek("toast.disconnected"))
		})
	}()
}

func (a *appModel) toggleMachineCollapse(machineID string) {
	cur := slices.Clone(a.machines.Peek())
	var nextCollapsed bool
	for i := range cur {
		if cur[i].ID == machineID {
			cur[i].Collapsed = !cur[i].Collapsed
			nextCollapsed = cur[i].Collapsed
			break
		}
	}
	a.machines.Set(cur)
	go func() { _ = a.svc.ToggleMachineCollapse(machineID, nextCollapsed) }()
}

func (a *appModel) deleteMachine(m ftpapp.Machine) {
	go func() {
		err := a.svc.DeleteMachine(m.ID)
		a.post(func() {
			if err != nil {
				a.toast(err.Error())
				return
			}
			a.clearMachineSessionLocalDirs(m.ID)
			next := slices.DeleteFunc(slices.Clone(a.machines.Peek()), func(x ftpapp.Machine) bool { return x.ID == m.ID })
			a.machines.Set(next)
			if a.activeMachineID.Peek() == m.ID {
				a.activeMachineID.Set("")
				a.activeSessionID.Set("")
				a.remoteLoadedSession.Set("")
				a.remote.path.Set("")
				a.remote.parentPath.Set("")
				a.remote.draftPath.Set("")
				a.remote.entries.Set([]ftpapp.FileEntry{})
				a.remote.errText.Set("")
			}
			a.toast(a.trfPeek("toast.deletedItem", m.Alias))
		})
	}()
}

func (a *appModel) deletePresetFolder(m ftpapp.Machine, f ftpapp.PresetFolder) {
	go func() {
		_ = a.svc.DisconnectSession(f.ID)
		updated, err := a.svc.DeletePresetFolder(m.ID, f.ID)
		a.post(func() {
			if err != nil {
				a.toast(err.Error())
				return
			}
			a.clearSessionLocalDir(f.ID)
			a.replaceMachine(updated)
			if a.activeSessionID.Peek() == f.ID {
				a.activeSessionID.Set("")
				a.remoteLoadedSession.Set("")
				a.remote.path.Set("")
				a.remote.parentPath.Set("")
				a.remote.draftPath.Set("")
				a.remote.entries.Set([]ftpapp.FileEntry{})
			}
			a.toast(a.trfPeek("toast.deletedItem", f.Name))
		})
	}()
}

func (a *appModel) replaceMachine(updated ftpapp.Machine) {
	next := slices.Clone(a.machines.Peek())
	for i := range next {
		if next[i].ID == updated.ID {
			next[i] = updated
			break
		}
	}
	a.machines.Set(next)
}

func (a *appModel) confirmDeleteMachine(m ftpapp.Machine) {
	a.openConfirm(
		a.trPeek("confirm.delMachineTitle"),
		a.trfPeek("confirm.delMachineMsg", m.Alias),
		a.trPeek("common.delete"),
		true,
		func() { a.deleteMachine(m) },
	)
}

func (a *appModel) confirmDeletePresetFolder(m ftpapp.Machine, f ftpapp.PresetFolder) {
	a.openConfirm(
		a.trPeek("confirm.delFolderTitle"),
		a.trfPeek("confirm.delFolderMsg", m.Alias, f.Name),
		a.trPeek("common.delete"),
		true,
		func() { a.deletePresetFolder(m, f) },
	)
}

func (a *appModel) previewRemoteFile(entry ftpapp.FileEntry) {
	if entry.IsDir || entry.Path == "" {
		return
	}
	if entry.Size > ftpapp.MaxPreviewFileSize {
		a.toast(a.trPeek("toast.previewTooLarge"))
		return
	}
	sessionID := a.activeSessionID.Peek()
	if sessionID == "" || !a.remoteConnectedPeek() {
		a.toast(a.trPeek("toast.connectFirst"))
		return
	}

	busyKey := sessionID + "|" + entry.Path
	if a.previewLoading.PeekHas(busyKey) {
		return
	}
	a.previewLoading.Add(busyKey)

	a.mu.Lock()
	openFn := a.openPreviewFn
	a.mu.Unlock()
	if openFn == nil {
		openFn = platform.OpenPreviewFile
	}

	go func() {
		cachedPath, err := a.svc.FetchRemoteForPreview(context.Background(), sessionID, entry)
		a.post(func() {
			defer a.previewLoading.Delete(busyKey)
			if err != nil {
				if err == ftpapp.ErrPreviewTooLarge {
					a.toast(a.trPeek("toast.previewTooLarge"))
				} else {
					a.toast(a.trfPeek("toast.previewFail", err.Error()))
				}
				return
			}
			if err := openFn(cachedPath, a.trPeek("menu.preview")); err != nil {
				a.toast(a.trfPeek("toast.previewFail", err.Error()))
			}
		})
	}()
}

func (a *appModel) startUpload(localPaths []string, targetRemoteDir string) {
	sessionID := a.activeSessionID.Peek()
	if sessionID == "" || !a.remoteConnectedPeek() {
		a.toast(a.trPeek("toast.connectFirst"))
		return
	}
	if targetRemoteDir == "" {
		targetRemoteDir = a.remote.path.Peek()
	}
	pathsCopy := slices.Clone(localPaths)
	go func() {
		conflicts, err := a.svc.CheckUploadConflicts(sessionID, pathsCopy, targetRemoteDir)
		if err == nil && len(conflicts) > 0 {
			a.post(func() {
				a.openConfirm(
					a.trPeek("confirm.overwriteTitle"),
					a.formatConflictMessage(conflicts),
					a.trPeek("confirm.overwriteBtn"),
					false,
					func() { a.execUploadNow(sessionID, pathsCopy, targetRemoteDir) },
				)
			})
			return
		}
		a.execUploadNow(sessionID, pathsCopy, targetRemoteDir)
	}()
}

func (a *appModel) execUploadNow(sessionID string, localPaths []string, targetRemoteDir string) {
	go func() {
		tasks, err := a.svc.StartUpload(sessionID, localPaths, targetRemoteDir)
		a.post(func() {
			if err != nil {
				a.toast(err.Error())
				return
			}
			if len(tasks) > 0 {
				a.transferCollapsed.Set(false)
			}
		})
	}()
}

func (a *appModel) startDownload(remotePaths []string, targetLocalDir string) {
	sessionID := a.activeSessionID.Peek()
	if sessionID == "" || !a.remoteConnectedPeek() {
		return
	}
	if targetLocalDir == "" {
		targetLocalDir = a.local.path.Peek()
	}
	pathsCopy := slices.Clone(remotePaths)
	go func() {
		conflicts, err := a.svc.CheckDownloadConflicts(pathsCopy, targetLocalDir)
		if err == nil && len(conflicts) > 0 {
			a.post(func() {
				a.openConfirm(
					a.trPeek("confirm.overwriteTitle"),
					a.formatConflictMessage(conflicts),
					a.trPeek("confirm.overwriteBtn"),
					false,
					func() { a.execDownloadNow(sessionID, pathsCopy, targetLocalDir) },
				)
			})
			return
		}
		a.execDownloadNow(sessionID, pathsCopy, targetLocalDir)
	}()
}

func (a *appModel) execDownloadNow(sessionID string, remotePaths []string, targetLocalDir string) {
	go func() {
		tasks, err := a.svc.StartDownload(sessionID, remotePaths, targetLocalDir)
		a.post(func() {
			if err != nil {
				a.toast(err.Error())
				return
			}
			if len(tasks) > 0 {
				a.transferCollapsed.Set(false)
			}
		})
	}()
}

func (a *appModel) cancelTransfer(taskID string) {
	go func() { _ = a.svc.CancelTransfer(taskID) }()
}

func (a *appModel) removeTransfer(taskID string) {
	go func() {
		rem := a.svc.RemoveTransfer(taskID)
		a.post(func() { a.transfers.Set(rem) })
	}()
}

func (a *appModel) clearFinishedTransfers() {
	go func() {
		rem := a.svc.ClearFinishedTransfers()
		a.post(func() { a.transfers.Set(rem) })
	}()
}

// revealTransferTask navigates to a transfer task's destination directory and highlights
// the transferred file (local pane for downloads, remote pane for uploads).
func (a *appModel) revealTransferTask(task ftpapp.TransferTask) {
	if task.TargetPath == "" {
		return
	}
	if task.Direction == ftpapp.TransferDownload {
		a.activePane.Set(sideLocal)
		a.loadLocal(task.TargetPath)
		return
	}

	a.activePane.Set(sideRemote)
	activeSID := a.activeSessionID.Peek()
	if task.SessionID != "" && task.SessionID == activeSID && a.remoteConnectedPeek() {
		a.loadRemote(activeSID, task.TargetPath)
		return
	}
	if task.SessionID == "" && task.MachineID == a.activeMachineID.Peek() && activeSID != "" && a.remoteConnectedPeek() {
		a.loadRemote(activeSID, task.TargetPath)
		return
	}

	var machine ftpapp.Machine
	var found bool
	for _, m := range a.machines.Peek() {
		if m.ID == task.MachineID {
			machine = m
			found = true
			break
		}
	}
	if !found {
		if activeSID != "" && a.remoteConnectedPeek() {
			a.loadRemote(activeSID, task.TargetPath)
		}
		return
	}

	sid := task.SessionID
	if sid == "" {
		for _, f := range machine.Folders {
			if st, ok := a.connections.Peek()[f.ID]; ok && st.Status == ftpapp.StatusConnected {
				sid = f.ID
				break
			}
		}
		if sid == "" && len(machine.Folders) > 0 {
			sid = machine.Folders[0].ID
		}
	}
	if sid == "" {
		return
	}

	prevSID := a.activeSessionID.Peek()
	a.activeMachineID.Set(machine.ID)
	a.activeSessionID.Set(sid)
	a.switchSessionLocalDir(prevSID, sid)
	nextFolders := maps.Clone(a.activeFolderByMachine.Peek())
	if nextFolders == nil {
		nextFolders = map[string]string{}
	}
	nextFolders[machine.ID] = sid
	a.activeFolderByMachine.Set(nextFolders)
	a.remote.loading.Set(true)
	a.remote.errText.Set("")

	go func() {
		res, err := a.svc.ConnectSession(context.Background(), machine.ID, sid, task.TargetPath)
		a.post(func() {
			if a.activeSessionID.Peek() != sid {
				return
			}
			a.remote.loading.Set(false)
			if err != nil {
				a.remote.errText.Set(err.Error())
				a.toast(a.trfPeek("toast.connectFail", machine.Alias, err.Error()))
				if res.Listing.Path != "" {
					a.applyRemoteListing(sid, res.Listing)
				}
				return
			}
			a.applyRemoteListing(sid, res.Listing)
		})
	}()
}
