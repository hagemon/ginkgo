package uiapp

import (
	"math"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo"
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
	suppressSelectAll bool
	pathInput         *ui.TextInputElement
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
	src := p.entries.Get()
	showHidden := p.showHidden.Get()
	key := p.sortKey.Get()
	asc := p.sortAsc.Get()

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

func (a *appModel) loadLocal(dir string) {
	a.local.loading.Set(true)
	a.local.errText.Set("")
	go func() {
		res, err := a.svc.ListLocal(dir)
		a.post(func() {
			a.local.loading.Set(false)
			if err != nil {
				a.local.errText.Set(err.Error())
				return
			}
			a.local.path.Set(res.Path)
			a.local.parentPath.Set(res.Parent)
			if !a.local.editingPath.Peek() {
				a.local.draftPath.Set(res.Path)
			}
			a.local.entries.Set(res.Entries)
			a.local.clearSelection()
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
