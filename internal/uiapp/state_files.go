package uiapp

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"

	"ginkgo/internal/ftpapp"
)

func (a *appModel) openRenameModal(side paneSide, entry ftpapp.FileEntry) {
	a.renameSide = side
	a.renameOldPath = entry.Path
	a.renameName.Set(entry.Name)
	a.renameError.Set("")
	a.renameModalOpen.Set(true)
}

func (a *appModel) submitRename() {
	newName := strings.TrimSpace(a.renameName.Peek())
	if newName == "" {
		a.renameError.Set(a.trPeek("rename.errEmpty"))
		return
	}
	side := a.renameSide
	oldPath := a.renameOldPath
	sessionID := a.activeSessionID.Peek()
	go func() {
		var err error
		if side == sideLocal {
			err = a.svc.RenameLocal(oldPath, newName)
		} else {
			err = a.svc.RenameRemote(sessionID, oldPath, newName)
		}
		a.post(func() {
			if err != nil {
				a.renameError.Set(err.Error())
				return
			}
			a.renameModalOpen.Set(false)
			if side == sideLocal {
				a.loadLocal(a.local.path.Peek())
			} else if sid := a.activeSessionID.Peek(); sid != "" {
				a.loadRemote(sid, a.remote.path.Peek())
			}
			a.toast(a.trPeek("toast.renamed"))
		})
	}()
}

func (a *appModel) openMkdirModal(side paneSide) {
	a.mkdirSide = side
	if side == sideLocal {
		a.mkdirParent = a.local.path.Peek()
	} else {
		a.mkdirParent = a.remote.path.Peek()
	}
	a.mkdirName.Set("")
	a.mkdirError.Set("")
	a.mkdirModalOpen.Set(true)
}

func (a *appModel) submitMkdir() {
	name := strings.TrimSpace(a.mkdirName.Peek())
	if name == "" {
		a.mkdirError.Set(a.trPeek("mkdir.errEmpty"))
		return
	}
	side := a.mkdirSide
	parent := a.mkdirParent
	sessionID := a.activeSessionID.Peek()
	go func() {
		var err error
		if side == sideLocal {
			err = a.svc.CreateLocalDir(parent, name)
		} else {
			err = a.svc.CreateRemoteDir(sessionID, parent, name)
		}
		a.post(func() {
			if err != nil {
				a.mkdirError.Set(err.Error())
				return
			}
			a.mkdirModalOpen.Set(false)
			if side == sideLocal {
				a.loadLocal(a.local.path.Peek())
			} else if sid := a.activeSessionID.Peek(); sid != "" {
				a.loadRemote(sid, a.remote.path.Peek())
			}
			a.toast(a.trPeek("toast.createdFolder"))
		})
	}()
}

func (a *appModel) copyLocalFiles(entries []ftpapp.FileEntry) {
	a.copyEntries(sideLocal, entries)
}

func (a *appModel) canPastePeek() bool {
	clip := a.fileClip.Peek()
	if clip.mode != clipNone && len(clip.entries) > 0 {
		return true
	}
	if a.readFilesFn != nil {
		if paths, err := a.readFilesFn(); err == nil && len(paths) > 0 {
			return true
		}
	}
	return false
}

func (a *appModel) copyEntries(side paneSide, entries []ftpapp.FileEntry) {
	if len(entries) == 0 {
		return
	}
	copied := slices.Clone(entries)
	sid := ""
	if side == sideRemote {
		sid = a.activeSessionID.Peek()
	}
	a.fileClip.Set(fileClipState{
		mode:      clipCopy,
		side:      side,
		sessionID: sid,
		entries:   copied,
	})
	if side == sideLocal {
		paths := make([]string, 0, len(copied))
		for _, e := range copied {
			if e.Path != "" {
				paths = append(paths, e.Path)
			}
		}
		if len(paths) > 0 {
			fn := a.copyFilesFn
			if fn == nil {
				fn = mygo.Clipboard.WriteFiles
			}
			_ = fn(paths...)
		}
	}
	if len(copied) == 1 {
		a.toast(a.trPeek("toast.copied"))
	} else {
		a.toast(a.trfPeek("toast.copiedMany", len(copied)))
	}
}

func (a *appModel) cutEntries(side paneSide, entries []ftpapp.FileEntry) {
	if len(entries) == 0 {
		return
	}
	copied := slices.Clone(entries)
	sid := ""
	if side == sideRemote {
		sid = a.activeSessionID.Peek()
	}
	a.fileClip.Set(fileClipState{
		mode:      clipCut,
		side:      side,
		sessionID: sid,
		entries:   copied,
	})
	if len(copied) == 1 {
		a.toast(a.trPeek("toast.cut"))
	} else {
		a.toast(a.trfPeek("toast.cutMany", len(copied)))
	}
}

func (a *appModel) shortcutCopy() {
	if a.anyModalOpen() || a.local.editingPath.Peek() || a.remote.editingPath.Peek() {
		return
	}
	side := a.activePane.Peek()
	if side == sideRemote {
		if !a.remoteConnectedPeek() {
			return
		}
		if sel := a.remote.selectedEntries(); len(sel) > 0 {
			a.copyEntries(sideRemote, sel)
		}
		return
	}
	if sel := a.local.selectedEntries(); len(sel) > 0 {
		a.copyEntries(sideLocal, sel)
	}
}

func (a *appModel) shortcutCut() {
	if a.anyModalOpen() || a.local.editingPath.Peek() || a.remote.editingPath.Peek() {
		return
	}
	side := a.activePane.Peek()
	if side == sideRemote {
		if !a.remoteConnectedPeek() {
			return
		}
		if sel := a.remote.selectedEntries(); len(sel) > 0 {
			a.cutEntries(sideRemote, sel)
		}
		return
	}
	if sel := a.local.selectedEntries(); len(sel) > 0 {
		a.cutEntries(sideLocal, sel)
	}
}

func (a *appModel) shortcutPaste() {
	if a.anyModalOpen() || a.local.editingPath.Peek() || a.remote.editingPath.Peek() {
		return
	}
	side := a.activePane.Peek()
	if side == sideRemote {
		a.pasteInto(sideRemote, a.remote.path.Peek())
		return
	}
	a.pasteInto(sideLocal, a.local.path.Peek())
}

func (a *appModel) pasteInto(targetSide paneSide, targetDir string) {
	if targetDir == "" {
		return
	}
	if targetSide == sideRemote && !a.remoteConnectedPeek() {
		a.toast(a.trPeek("toast.connectFirst"))
		return
	}

	clip := a.fileClip.Peek()
	if clip.mode == clipNone || len(clip.entries) == 0 {
		// Fall back to external OS file clipboard (e.g. copied in Finder/Explorer).
		if a.readFilesFn != nil {
			if paths, err := a.readFilesFn(); err == nil && len(paths) > 0 {
				var ext []ftpapp.FileEntry
				for _, p := range paths {
					if st, serr := os.Stat(p); serr == nil {
						ext = append(ext, ftpapp.FileEntry{
							Name:  filepath.Base(p),
							Path:  p,
							IsDir: st.IsDir(),
							Size:  st.Size(),
						})
					}
				}
				if len(ext) > 0 {
					clip = fileClipState{mode: clipCopy, side: sideLocal, entries: ext}
				}
			}
		}
	}
	if clip.mode == clipNone || len(clip.entries) == 0 {
		return
	}

	paths := make([]string, 0, len(clip.entries))
	for _, e := range clip.entries {
		if e.Path != "" {
			paths = append(paths, e.Path)
		}
	}
	if len(paths) == 0 {
		return
	}

	// Cross-pane paste -> transfer via upload/download queue.
	if clip.side == sideLocal && targetSide == sideRemote {
		a.startUpload(paths, targetDir)
		if clip.mode == clipCut {
			a.fileClip.Set(fileClipState{})
		}
		return
	}
	if clip.side == sideRemote && targetSide == sideLocal {
		a.startDownload(paths, targetDir)
		if clip.mode == clipCut {
			a.fileClip.Set(fileClipState{})
		}
		return
	}

	// Same-pane paste: Local -> Local.
	if targetSide == sideLocal {
		isCut := clip.mode == clipCut
		execLocal := func() {
			go func() {
				var err error
				if isCut {
					err = a.svc.MoveLocal(paths, targetDir)
				} else {
					err = a.svc.CopyLocal(paths, targetDir)
				}
				a.post(func() {
					if err != nil {
						a.toast(a.trfPeek("toast.opFail", err.Error()))
						return
					}
					if isCut {
						a.fileClip.Set(fileClipState{})
						a.toast(a.trPeek("toast.moved"))
					} else {
						a.toast(a.trPeek("toast.pasted"))
					}
					a.loadLocal(a.local.path.Peek())
				})
			}()
		}
		go func() {
			conflicts, _ := a.svc.CheckLocalTargetConflicts(paths, targetDir)
			a.post(func() {
				if len(conflicts) > 0 {
					a.confirmOverwrite(conflicts, execLocal)
					return
				}
				execLocal()
			})
		}()
		return
	}

	// Same-pane paste: Remote -> Remote.
	sessionID := a.activeSessionID.Peek()
	if sessionID == "" {
		a.toast(a.trPeek("toast.connectFirst"))
		return
	}
	isCut := clip.mode == clipCut
	entries := slices.Clone(clip.entries)
	go func() {
		var err error
		if isCut {
			err = a.svc.MoveRemote(sessionID, entries, targetDir)
		} else {
			err = a.svc.CopyRemote(context.Background(), sessionID, entries, targetDir)
		}
		a.post(func() {
			if err != nil {
				a.toast(a.trfPeek("toast.opFail", err.Error()))
				return
			}
			if isCut {
				a.fileClip.Set(fileClipState{})
				a.toast(a.trPeek("toast.moved"))
			} else {
				a.toast(a.trPeek("toast.pasted"))
			}
			if sid := a.activeSessionID.Peek(); sid != "" {
				a.loadRemote(sid, a.remote.path.Peek())
			}
		})
	}()
}

// moveDraggedEntries handles same-pane drag-and-drop onto a folder row or '..' parent row.
func (a *appModel) moveDraggedEntries(side paneSide, rawPaths []string, targetDir string) {
	if len(rawPaths) == 0 || targetDir == "" {
		return
	}
	if side == sideLocal {
		var filtered []string
		for _, p := range rawPaths {
			if p == targetDir || filepath.Dir(p) == targetDir {
				continue
			}
			filtered = append(filtered, p)
		}
		if len(filtered) == 0 {
			return
		}
		execMove := func() {
			go func() {
				err := a.svc.MoveLocal(filtered, targetDir)
				a.post(func() {
					if err != nil {
						a.toast(a.trfPeek("toast.opFail", err.Error()))
						return
					}
					a.toast(a.trPeek("toast.moved"))
					a.loadLocal(a.local.path.Peek())
				})
			}()
		}
		go func() {
			conflicts, _ := a.svc.CheckLocalTargetConflicts(filtered, targetDir)
			a.post(func() {
				if len(conflicts) > 0 {
					a.confirmOverwrite(conflicts, execMove)
					return
				}
				execMove()
			})
		}()
		return
	}

	sessionID := a.activeSessionID.Peek()
	if sessionID == "" || !a.remoteConnectedPeek() {
		return
	}
	byPath := make(map[string]ftpapp.FileEntry)
	for _, e := range a.remote.entries.Peek() {
		byPath[e.Path] = e
	}
	var entries []ftpapp.FileEntry
	for _, p := range rawPaths {
		if p == targetDir {
			continue
		}
		if e, ok := byPath[p]; ok {
			entries = append(entries, e)
		} else {
			entries = append(entries, ftpapp.FileEntry{Name: filepath.Base(p), Path: p})
		}
	}
	if len(entries) == 0 {
		return
	}
	go func() {
		err := a.svc.MoveRemote(sessionID, entries, targetDir)
		a.post(func() {
			if err != nil {
				a.toast(a.trfPeek("toast.opFail", err.Error()))
				return
			}
			a.toast(a.trPeek("toast.moved"))
			if sid := a.activeSessionID.Peek(); sid != "" {
				a.loadRemote(sid, a.remote.path.Peek())
			}
		})
	}()
}

func (a *appModel) openZipModal(side paneSide, entries []ftpapp.FileEntry) {
	if len(entries) == 0 {
		return
	}
	a.zipSide = side
	if side == sideLocal {
		a.zipParent = a.local.path.Peek()
	} else {
		a.zipParent = a.remote.path.Peek()
	}
	a.zipEntries = slices.Clone(entries)

	defName := "archive.zip"
	if len(entries) == 1 {
		base := entries[0].Name
		if !entries[0].IsDir {
			if ext := filepath.Ext(base); ext != "" && len(ext) < len(base) {
				base = strings.TrimSuffix(base, ext)
			}
		}
		if base != "" {
			defName = base + ".zip"
		}
	}
	a.zipName.Set(defName)
	a.zipError.Set("")
	a.zipRunning.Set(false)
	a.zipModalOpen.Set(true)
}

func (a *appModel) submitZip() {
	if a.zipRunning.Peek() {
		return
	}
	name := strings.TrimSpace(a.zipName.Peek())
	if name == "" {
		a.zipError.Set(a.trPeek("zip.errEmpty"))
		return
	}
	side := a.zipSide
	parent := a.zipParent
	entries := slices.Clone(a.zipEntries)
	sessionID := a.activeSessionID.Peek()
	a.zipError.Set("")
	a.zipRunning.Set(true)

	go func() {
		var created string
		var err error
		if side == sideLocal {
			paths := make([]string, len(entries))
			for i, e := range entries {
				paths[i] = e.Path
			}
			created, err = a.svc.ZipLocal(parent, paths, name)
		} else {
			created, err = a.svc.ZipRemote(context.Background(), sessionID, parent, entries, name)
		}
		a.post(func() {
			a.zipRunning.Set(false)
			if err != nil {
				a.zipError.Set(err.Error())
				return
			}
			a.zipModalOpen.Set(false)
			if side == sideLocal {
				a.loadLocal(a.local.path.Peek())
			} else if sid := a.activeSessionID.Peek(); sid != "" {
				a.loadRemote(sid, a.remote.path.Peek())
			}
			a.toast(a.trfPeek("toast.zipped", filepath.Base(created)))
		})
	}()
}

func (a *appModel) openDeleteConfirm(side paneSide, entries []ftpapp.FileEntry) {
	if len(entries) == 0 {
		return
	}
	copied := slices.Clone(entries)
	var msg string
	if len(copied) == 1 {
		msg = a.trfPeek("confirm.delOneMsg", copied[0].Name)
	} else {
		msg = a.trfPeek("confirm.delManyMsg", len(copied))
	}
	a.openConfirm(a.trPeek("confirm.delFileTitle"), msg, a.trPeek("common.delete"), true, func() {
		a.execDeleteFiles(side, copied)
	})
}

func (a *appModel) execDeleteFiles(side paneSide, entries []ftpapp.FileEntry) {
	sessionID := a.activeSessionID.Peek()
	go func() {
		var err error
		if side == sideLocal {
			paths := make([]string, len(entries))
			for i, e := range entries {
				paths[i] = e.Path
			}
			err = a.svc.DeleteLocal(paths)
		} else {
			err = a.svc.DeleteRemote(sessionID, entries)
		}
		a.post(func() {
			if err != nil {
				a.toast(a.trfPeek("toast.deleteFail", err.Error()))
				return
			}
			if side == sideLocal {
				a.loadLocal(a.local.path.Peek())
			} else if sid := a.activeSessionID.Peek(); sid != "" {
				a.loadRemote(sid, a.remote.path.Peek())
			}
			a.toast(a.trPeek("toast.deleted"))
		})
	}()
}
