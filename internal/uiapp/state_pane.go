package uiapp

import (
	"math"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"ginkgo/internal/ftpapp"
)

type paneState struct {
	side              paneSide
	path              *ui.Signal[string]
	parentPath        *ui.Signal[string]
	draftPath         *ui.Signal[string]
	editingPath       *ui.Signal[bool]
	entries           *ui.Signal[[]ftpapp.FileEntry]
	showHidden        *ui.Signal[bool]
	loading           *ui.Signal[bool]
	errText           *ui.Signal[string]
	selected          *ui.Set[string]
	lastClick         int
	sortKey           *ui.Signal[sortKey]
	sortAsc           *ui.Signal[bool]
	dropOver          *ui.Signal[bool]
	folderDrop        *ui.Signal[string]
	completions       *ui.Signal[[]string]
	compIndex         *ui.Signal[int]
	compSeq           uint64
	loadSeq           uint64
	suppressSelectAll bool
	pathInput         *ui.TextInputElement
	fileList          *ui.ListElement[ftpapp.FileEntry, string]
}

func newPaneState(side paneSide) *paneState {
	return &paneState{
		side:        side,
		path:        ui.NewSignal(""),
		parentPath:  ui.NewSignal(""),
		draftPath:   ui.NewSignal(""),
		editingPath: ui.NewSignal(false),
		entries:     ui.NewSignalFunc([]ftpapp.FileEntry{}, nil),
		showHidden:  ui.NewSignal(false),
		loading:     ui.NewSignal(false),
		errText:     ui.NewSignal(""),
		selected:    ui.NewSet[string](),
		lastClick:   -1,
		sortKey:     ui.NewSignal(sortByName),
		sortAsc:     ui.NewSignal(true),
		dropOver:    ui.NewSignal(false),
		folderDrop:  ui.NewSignal(""),
		completions: ui.NewSignalFunc([]string{}, nil),
		compIndex:   ui.NewSignal(0),
	}
}

func (p *paneState) sortedEntries() []ftpapp.FileEntry {
	return sortedEntriesFrom(p.entries.Get(), p.showHidden.Get(), p.sortKey.Get(), p.sortAsc.Get())
}

func (p *paneState) sortedEntriesPeek() []ftpapp.FileEntry {
	return sortedEntriesFrom(p.entries.Peek(), p.showHidden.Peek(), p.sortKey.Peek(), p.sortAsc.Peek())
}

func sortedEntriesFrom(src []ftpapp.FileEntry, showHidden bool, key sortKey, asc bool) []ftpapp.FileEntry {
	out := make([]ftpapp.FileEntry, 0, len(src))
	for _, e := range src {
		if !showHidden && ftpapp.IsHiddenFileName(e.Name) {
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		var cmp int
		switch key {
		case sortBySize:
			switch {
			case out[i].Size < out[j].Size:
				cmp = -1
			case out[i].Size > out[j].Size:
				cmp = 1
			}
		case sortByModTime:
			switch {
			case out[i].ModTime < out[j].ModTime:
				cmp = -1
			case out[i].ModTime > out[j].ModTime:
				cmp = 1
			}
		default:
			li := strings.ToLower(out[i].Name)
			lj := strings.ToLower(out[j].Name)
			cmp = strings.Compare(li, lj)
			if cmp == 0 {
				cmp = strings.Compare(out[i].Name, out[j].Name)
			}
		}
		if asc {
			return cmp < 0
		}
		return cmp > 0
	})
	return out
}

func (p *paneState) toggleSort(key sortKey) {
	if p.sortKey.Peek() == key {
		p.sortAsc.Set(!p.sortAsc.Peek())
	} else {
		p.sortKey.Set(key)
		p.sortAsc.Set(key == sortByName)
	}
}

func (p *paneState) clearSelection() {
	p.selected.Clear()
	p.lastClick = -1
}

func (p *paneState) selectedEntries() []ftpapp.FileEntry {
	if p.selected.PeekLen() == 0 {
		return nil
	}
	var out []ftpapp.FileEntry
	for _, e := range p.entries.Peek() {
		if p.selected.PeekHas(e.Path) {
			out = append(out, e)
		}
	}
	return out
}

func (p *paneState) selectEntry(entryPath string, idx int, mods ui.Modifiers, visible []ftpapp.FileEntry) {
	if mods&ui.Shift != 0 && p.lastClick >= 0 && p.lastClick < len(visible) && idx >= 0 && idx < len(visible) {
		lo, hi := min(p.lastClick, idx), max(p.lastClick, idx)
		keys := make([]string, 0, hi-lo+1)
		for i := lo; i <= hi; i++ {
			keys = append(keys, visible[i].Path)
		}
		p.selected.Replace(keys...)
		return
	}
	if mods&ui.Cmd != 0 {
		p.selected.Toggle(entryPath)
		p.lastClick = idx
		return
	}
	p.selected.Replace(entryPath)
	p.lastClick = idx
}

func (p *paneState) selectedEntriesFor(target ftpapp.FileEntry) []ftpapp.FileEntry {
	if p.selected.PeekHas(target.Path) && p.selected.PeekLen() > 0 {
		var out []ftpapp.FileEntry
		for _, e := range p.entries.Peek() {
			if p.selected.PeekHas(e.Path) {
				out = append(out, e)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	p.selected.Replace(target.Path)
	return []ftpapp.FileEntry{target}
}

func (p *paneState) dragPathsFor(entryPath string) []string {
	if p.selected.PeekHas(entryPath) && p.selected.PeekLen() > 0 {
		out := make([]string, 0, p.selected.PeekLen())
		for _, e := range p.entries.Peek() {
			if p.selected.PeekHas(e.Path) {
				out = append(out, e.Path)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	p.selected.Replace(entryPath)
	return []string{entryPath}
}

func (p *paneState) clearCompletions() {
	p.compSeq++
	if len(p.completions.Peek()) > 0 {
		p.completions.Set([]string{})
	}
	p.compIndex.Set(0)
}

func (a *appModel) focusPathBar() {
	target := a.hoveredPane
	if target == "" {
		target = a.activePane.Peek()
	}
	if target == sideRemote && a.remoteConnectedPeek() && a.remote.pathInput != nil {
		a.activePane.Set(sideRemote)
		a.remote.pathInput.Focus()
		txt := a.remote.draftPath.Peek()
		a.remote.pathInput.SetTextSelection(0, len(txt))
		return
	}
	if a.local.pathInput != nil {
		a.activePane.Set(sideLocal)
		a.local.pathInput.Focus()
		txt := a.local.draftPath.Peek()
		a.local.pathInput.SetTextSelection(0, len(txt))
	}
}

func (a *appModel) updateCompletions(p *paneState) {
	if !p.editingPath.Peek() {
		p.clearCompletions()
		return
	}
	input := p.draftPath.Peek()
	showHidden := p.showHidden.Peek()
	p.compSeq++
	seq := p.compSeq

	if p.side == sideLocal {
		go func() {
			matches := a.svc.CompleteLocalDirs(input, showHidden)
			a.post(func() {
				if p.compSeq != seq || !p.editingPath.Peek() {
					return
				}
				p.completions.Set(matches)
				p.compIndex.Set(0)
			})
		}()
		return
	}

	sessionID := a.activeSessionID.Peek()
	if sessionID == "" || !a.remoteConnectedPeek() {
		p.clearCompletions()
		return
	}
	go func() {
		matches := a.svc.CompleteRemoteDirs(sessionID, input, showHidden)
		a.post(func() {
			if p.compSeq != seq || !p.editingPath.Peek() {
				return
			}
			p.completions.Set(matches)
			p.compIndex.Set(0)
		})
	}()
}

func (a *appModel) acceptCompletion(p *paneState, chosen string) {
	if chosen == "" {
		return
	}
	end := utf8.RuneCountInString(chosen)
	if p.pathInput != nil {
		p.suppressSelectAll = true
		p.pathInput.Focus()
		p.pathInput.ReplaceText(0, math.MaxInt, chosen)
		p.pathInput.SetTextSelection(end, end)
		p.suppressSelectAll = false
	} else {
		p.draftPath.Set(chosen)
	}
	a.updateCompletions(p)
}

func (p *paneState) applyListing(res ftpapp.ListResult) {
	p.path.Set(res.Path)
	p.parentPath.Set(res.Parent)
	if !p.editingPath.Peek() || p.draftPath.Peek() != res.Path {
		p.draftPath.Set(res.Path)
	}
	p.entries.Set(res.Entries)
	if res.HighlightPath != "" {
		// If user explicitly navigated to a hidden file, reveal hidden files so it is visible & highlighted.
		for _, e := range res.Entries {
			if e.Path == res.HighlightPath && ftpapp.IsHiddenFileName(e.Name) && !p.showHidden.Peek() {
				p.showHidden.Set(true)
				break
			}
		}
		p.selected.Replace(res.HighlightPath)
		vis := p.sortedEntriesPeek()
		p.lastClick = slices.IndexFunc(vis, func(e ftpapp.FileEntry) bool { return e.Path == res.HighlightPath })
		return
	}
	p.clearSelection()
}

func (a *appModel) scheduleScrollTo(p *paneState, targetPath string) {
	if targetPath == "" {
		return
	}
	a.post(func() {
		if p.fileList == nil || !p.fileList.Valid() {
			return
		}
		vis := p.sortedEntriesPeek()
		idx := slices.IndexFunc(vis, func(e ftpapp.FileEntry) bool { return e.Path == targetPath })
		if idx >= 0 {
			p.fileList.ScrollTo(idx, s.Center)
		}
	})
}

func (a *appModel) loadLocal(dir string) {
	a.local.loadSeq++
	seq := a.local.loadSeq
	ownerSID := a.activeSessionID.Peek()
	a.local.loading.Set(true)
	a.local.errText.Set("")
	go func() {
		res, err := a.svc.ListLocal(dir)
		a.post(func() {
			if a.local.loadSeq != seq {
				return
			}
			a.local.loading.Set(false)
			if err != nil {
				a.local.errText.Set(err.Error())
				return
			}
			a.local.applyListing(res)
			if ownerSID != "" && a.activeSessionID.Peek() == ownerSID && a.isSessionTracked(ownerSID) {
				a.sessionLocalDirs[ownerSID] = res.Path
			}
			if res.HighlightPath != "" {
				a.scheduleScrollTo(a.local, res.HighlightPath)
			}
		})
	}()
}

func (a *appModel) setDefaultLocalDir(dir string) {
	if dir == "" {
		return
	}
	go func() {
		cfg, err := a.svc.SetDefaultLocalDir(dir)
		a.post(func() {
			if err != nil {
				a.toast(err.Error())
				return
			}
			a.defaultLocalDir.Set(cfg.DefaultLocalDir)
			a.settingsLocalDir.Set(cfg.DefaultLocalDir)
			a.toast(a.trPeek("toast.defaultLocalSet"))
		})
	}()
}

func (a *appModel) pickLocalFolder() {
	a.mu.Lock()
	win := a.win
	a.mu.Unlock()
	initial := a.local.path.Peek()
	if initial == "" {
		initial = a.defaultLocalDir.Peek()
	}
	go func() {
		picked, err := a.svc.PickLocalFolder(win, initial)
		if err != nil || picked == "" {
			return
		}
		a.post(func() { a.loadLocal(picked) })
	}()
}

func (a *appModel) openLocalFile(filePath string) {
	if filePath == "" {
		return
	}
	go func() {
		if err := mygo.Shell.OpenPath(filePath); err != nil {
			a.post(func() { a.toast(err.Error()) })
		}
	}()
}

func (a *appModel) revealLocalItem(filePath string) {
	if filePath == "" {
		return
	}
	a.mu.Lock()
	fn := a.revealLocalFn
	a.mu.Unlock()
	if fn == nil {
		fn = mygo.Shell.RevealItem
	}
	go func() {
		if err := fn(filePath); err != nil {
			a.post(func() { a.toast(err.Error()) })
		}
	}()
}
