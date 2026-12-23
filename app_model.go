package main

import (
	"context"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"ginkgo/internal/ftpapp"
)

type paneSide string

const (
	sideLocal  paneSide = "local"
	sideRemote paneSide = "remote"
)

type sortKey string

const (
	sortByName    sortKey = "name"
	sortBySize    sortKey = "size"
	sortByModTime sortKey = "modTime"
)

// fileDrag is the typed value carried across panes by MyGo's native drag-and-drop.
type fileDrag struct {
	Side  paneSide
	Paths []string
}

type fileClipMode string

const (
	clipNone fileClipMode = ""
	clipCopy fileClipMode = "copy"
	clipCut  fileClipMode = "cut"
)

type fileClipState struct {
	mode      fileClipMode
	side      paneSide
	sessionID string
	entries   []ftpapp.FileEntry
}

type paneState struct {
	side        paneSide
	path        *ui.Signal[string]
	parentPath  *ui.Signal[string]
	draftPath   *ui.Signal[string]
	editingPath *ui.Signal[bool]
	entries     *ui.Signal[[]ftpapp.FileEntry]
	showHidden  *ui.Signal[bool]
	loading     *ui.Signal[bool]
	errText     *ui.Signal[string]
	selected    *ui.Set[string]
	lastClick   int
	sortKey     *ui.Signal[sortKey]
	sortAsc     *ui.Signal[bool]
	dropOver    *ui.Signal[bool]
	folderDrop  *ui.Signal[string]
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

// appModel owns all reactive UI state and bridges to internal/ftpapp.Service.
type appModel struct {
	svc *ftpapp.Service

	mu  sync.Mutex
	win *mygo.Window
	ctx *ui.Context

	// Config & sidebar signals
	defaultLocalDir *ui.Signal[string]
	githubRepo      *ui.Signal[string]
	themeMode       *ui.Signal[string]
	language        *ui.Signal[string]
	appIcon         *ui.Signal[string]
	sidebarHidden   *ui.Signal[bool]
	sidebarWidth    *ui.Signal[float32]
	machines        *ui.Signal[[]ftpapp.Machine]

	// Live remote connection & transfer signals (connections keyed by sessionID = folder.ID)
	connections           *ui.Signal[map[string]ftpapp.ConnectionState]
	transfers             *ui.Signal[[]ftpapp.TransferTask]
	transferCollapsed     *ui.Signal[bool]
	activeMachineID       *ui.Signal[string]
	activeSessionID       *ui.Signal[string]
	activeFolderByMachine *ui.Signal[map[string]string]

	// Panes & layout
	local        *paneState
	remote       *paneState
	activePane   *ui.Signal[paneSide]
	hoveredPane  paneSide
	splitRatio   *ui.Signal[float32]
	winMaximized *ui.Signal[bool]
	fileClip     *ui.Signal[fileClipState]

	// Add/Edit Machine modal signals
	machineModalOpen   *ui.Signal[bool]
	machineModalEditID *ui.Signal[string]
	mfAlias            *ui.Signal[string]
	mfFolderName       *ui.Signal[string]
	mfDefaultDir       *ui.Signal[string]
	mfProtocolIdx      *ui.Signal[int]
	mfHost             *ui.Signal[string]
	mfPort             *ui.Signal[string]
	mfPortTouched      bool
	mfUsername         *ui.Signal[string]
	mfPassword         *ui.Signal[string]
	mfPrivateKey       *ui.Signal[string]
	mfError            *ui.Signal[string]
	mfTesting          *ui.Signal[bool]
	mfTestOK           *ui.Signal[bool]
	mfTestMsg          *ui.Signal[string]

	// Add Preset Folder modal signals
	folderModalOpen      *ui.Signal[bool]
	folderModalMachineID *ui.Signal[string]
	folderModalAlias     *ui.Signal[string]
	ffPath               *ui.Signal[string]
	ffName               *ui.Signal[string]
	ffError              *ui.Signal[string]

	// Settings modal signals
	settingsOpen     *ui.Signal[bool]
	settingsTab      *ui.Signal[string]
	settingsLocalDir *ui.Signal[string]
	settingsError    *ui.Signal[string]
	updateChecking   *ui.Signal[bool]
	updateInstalling *ui.Signal[bool]
	updateProgress   *ui.Signal[int]
	updateResult     *ui.Signal[ftpapp.UpdateCheckResult]
	cliStatus        *ui.Signal[ftpapp.CLIStatus]
	cliBusy          *ui.Signal[bool]
	cliWSLDistro     *ui.Signal[string]

	// File operations modals (Rename, New Folder, Zip)
	renameModalOpen *ui.Signal[bool]
	renameSide      paneSide
	renameOldPath   string
	renameName      *ui.Signal[string]
	renameError     *ui.Signal[string]

	mkdirModalOpen *ui.Signal[bool]
	mkdirSide      paneSide
	mkdirParent    string
	mkdirName      *ui.Signal[string]
	mkdirError     *ui.Signal[string]

	zipModalOpen *ui.Signal[bool]
	zipSide      paneSide
	zipParent    string
	zipEntries   []ftpapp.FileEntry
	zipName      *ui.Signal[string]
	zipError     *ui.Signal[string]
	zipRunning   *ui.Signal[bool]

	copyFilesFn    func(paths ...string) error
	readFilesFn    func() ([]string, error)
	openPreviewFn  func(localPath, titlePrefix string) error
	previewLoading *ui.Set[string]

	// Unified confirmation modal (used for all delete actions & file overwrite prompts)
	confirmOpen     *ui.Signal[bool]
	confirmTitle    *ui.Signal[string]
	confirmMessage  *ui.Signal[string]
	confirmBtnLabel *ui.Signal[string]
	confirmDanger   *ui.Signal[bool]
	confirmAction   func()
}

func newAppModel(svc *ftpapp.Service) *appModel {
	boot := svc.Bootstrap()
	connMap := make(map[string]ftpapp.ConnectionState, len(boot.Connections))
	for _, c := range boot.Connections {
		key := c.SessionID
		if key == "" {
			key = c.MachineID
		}
		connMap[key] = c
	}
	w := float32(boot.Config.SidebarWidth)
	if w < 190 || w > 420 {
		w = 248
	}

	theme := boot.Config.Theme
	if theme == "" {
		theme = "system"
	}
	lang := boot.Config.Language
	if lang == "" {
		lang = "zh-CN"
	}
	iconName := boot.Config.Icon
	if iconName == "" {
		iconName = "default"
	}

	m := &appModel{
		svc:                   svc,
		defaultLocalDir:       ui.NewSignal(boot.Config.DefaultLocalDir),
		githubRepo:            ui.NewSignal(boot.Config.GitHubRepo),
		themeMode:             ui.NewSignal(theme),
		language:              ui.NewSignal(lang),
		appIcon:               ui.NewSignal(iconName),
		sidebarHidden:         ui.NewSignal(boot.Config.SidebarHidden),
		sidebarWidth:          ui.NewSignal(w),
		machines:              ui.NewSignalFunc(boot.Config.Machines, nil),
		connections:           ui.NewSignalFunc(connMap, nil),
		transfers:             ui.NewSignalFunc(boot.Transfers, nil),
		transferCollapsed:     ui.NewSignal(false),
		activeMachineID:       ui.NewSignal(""),
		activeSessionID:       ui.NewSignal(""),
		activeFolderByMachine: ui.NewSignalFunc(map[string]string{}, nil),
		local:                 newPaneState(sideLocal),
		remote:                newPaneState(sideRemote),
		activePane:            ui.NewSignal(sideLocal),
		splitRatio:            ui.NewSignal(float32(0.5)),
		winMaximized:          ui.NewSignal(false),
		fileClip:              ui.NewSignalFunc(fileClipState{}, nil),

		machineModalOpen:   ui.NewSignal(false),
		machineModalEditID: ui.NewSignal(""),
		mfAlias:            ui.NewSignal(""),
		mfFolderName:       ui.NewSignal(""),
		mfDefaultDir:       ui.NewSignal("~"),
		mfProtocolIdx:      ui.NewSignal(0),
		mfHost:             ui.NewSignal(""),
		mfPort:             ui.NewSignal("21"),
		mfUsername:         ui.NewSignal(""),
		mfPassword:         ui.NewSignal(""),
		mfPrivateKey:       ui.NewSignal(""),
		mfError:            ui.NewSignal(""),
		mfTesting:          ui.NewSignal(false),
		mfTestOK:           ui.NewSignal(false),
		mfTestMsg:          ui.NewSignal(""),

		folderModalOpen:      ui.NewSignal(false),
		folderModalMachineID: ui.NewSignal(""),
		folderModalAlias:     ui.NewSignal(""),
		ffPath:               ui.NewSignal("/"),
		ffName:               ui.NewSignal(""),
		ffError:              ui.NewSignal(""),

		settingsOpen:     ui.NewSignal(false),
		settingsTab:      ui.NewSignal("general"),
		settingsLocalDir: ui.NewSignal(boot.Config.DefaultLocalDir),
		settingsError:    ui.NewSignal(""),
		updateChecking:   ui.NewSignal(false),
		updateInstalling: ui.NewSignal(false),
		updateProgress:   ui.NewSignal(0),
		updateResult: ui.NewSignal(ftpapp.UpdateCheckResult{
			CurrentVersion: appVersion,
			LatestVersion:  appVersion,
			Message:        "",
		}),
		cliStatus:    ui.NewSignalFunc(ftpapp.CLIStatus{}, nil),
		cliBusy:      ui.NewSignal(false),
		cliWSLDistro: ui.NewSignal(""),

		renameModalOpen: ui.NewSignal(false),
		renameName:      ui.NewSignal(""),
		renameError:     ui.NewSignal(""),

		mkdirModalOpen: ui.NewSignal(false),
		mkdirName:      ui.NewSignal(""),
		mkdirError:     ui.NewSignal(""),

		zipModalOpen: ui.NewSignal(false),
		zipName:      ui.NewSignal(""),
		zipError:     ui.NewSignal(""),
		zipRunning:   ui.NewSignal(false),
		copyFilesFn:    mygo.Clipboard.WriteFiles,
		readFilesFn:    mygo.Clipboard.ReadFiles,
		openPreviewFn:  openPreviewFile,
		previewLoading: ui.NewSet[string](),

		confirmOpen:     ui.NewSignal(false),
		confirmTitle:    ui.NewSignal(""),
		confirmMessage:  ui.NewSignal(""),
		confirmBtnLabel: ui.NewSignal("确定"),
		confirmDanger:   ui.NewSignal(true),
	}

	startLocal := boot.Config.DefaultLocalDir
	if startLocal == "" {
		startLocal = boot.HomeDir
	}
	if startLocal != "" {
		if res, err := svc.ListLocal(startLocal); err == nil {
			m.local.path.Set(res.Path)
			m.local.parentPath.Set(res.Parent)
			m.local.draftPath.Set(res.Path)
			m.local.entries.Set(res.Entries)
		}
	}
	return m
}

func (a *appModel) attachWindow(win *mygo.Window) {
	a.mu.Lock()
	a.win = win
	a.mu.Unlock()
}

func (a *appModel) attachContext(c *ui.Context) {
	a.mu.Lock()
	a.ctx = c
	a.mu.Unlock()
	a.applyContextTheme(a.themeMode.Peek())
}

func (a *appModel) applyContextTheme(mode string) {
	a.mu.Lock()
	c := a.ctx
	hasWin := a.win != nil
	a.mu.Unlock()

	if hasWin {
		switch mode {
		case "dark":
			mygo.Theme.SetSource(mygo.ThemeDark)
		case "light":
			mygo.Theme.SetSource(mygo.ThemeLight)
		default:
			mygo.Theme.SetSource(mygo.ThemeSystem)
		}
	}
	if c != nil {
		switch mode {
		case "dark":
			c.SetTheme(ui.DarkTheme())
		case "light":
			c.SetTheme(ui.LightTheme())
		default:
			c.SetTheme(nil)
		}
	}
}

func (a *appModel) setThemeMode(mode string) {
	if mode != "dark" && mode != "light" {
		mode = "system"
	}
	a.themeMode.Set(mode)
	a.applyContextTheme(mode)
	lang := a.language.Peek()
	go func() { _, _ = a.svc.SetAppearance(mode, lang) }()
}

func (a *appModel) persistLanguage(lang string) {
	mode := a.themeMode.Peek()
	go func() { _, _ = a.svc.SetAppearance(mode, lang) }()
}

func (a *appModel) setAppIcon(name string) {
	if name != "dotmatrix" {
		name = "default"
	}
	a.appIcon.Set(name)
	a.applySystemAppIcon(name, true)
	go func() { _, _ = a.svc.SetAppIcon(name) }()
}

func (a *appModel) applySystemAppIcon(name string, updateBundle bool) {
	a.mu.Lock()
	win := a.win
	a.mu.Unlock()
	if win == nil {
		return
	}
	if name == "dotmatrix" {
		_ = mygo.App.Dock.SetIcon(logoDotMatrixPNG)
		_ = win.SetIcon(logoDotMatrixPNG)
		if updateBundle {
			setPlatformAppBundleIcon(logoDotMatrixPNG)
		}
		return
	}
	_ = mygo.App.Dock.SetIcon(nil)
	_ = win.SetIcon(logoPNG)
	if updateBundle {
		setPlatformAppBundleIcon(nil)
	}
}

func (a *appModel) post(fn func()) {
	a.mu.Lock()
	c := a.ctx
	win := a.win
	a.mu.Unlock()
	if c != nil {
		c.Post(fn)
		return
	}
	if win != nil {
		win.Update(fn)
	}
}

func (a *appModel) toast(msg string) {
	a.mu.Lock()
	c := a.ctx
	a.mu.Unlock()
	if c != nil && msg != "" {
		c.Toast(msg)
	}
}

func (a *appModel) openURL(u string) {
	a.mu.Lock()
	c := a.ctx
	a.mu.Unlock()
	if c != nil && u != "" {
		c.OpenURL(u)
	}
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
		openFn = openPreviewFile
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

func (a *appModel) onConnectionEvent(state ftpapp.ConnectionState) {
	a.post(func() {
		key := state.SessionID
		if key == "" {
			key = state.MachineID
		}
		next := maps.Clone(a.connections.Peek())
		if next == nil {
			next = map[string]ftpapp.ConnectionState{}
		}
		next[key] = state
		a.connections.Set(next)
	})
}

func (a *appModel) onTransferEvent(task ftpapp.TransferTask) {
	a.post(func() {
		cur := slices.Clone(a.transfers.Peek())
		found := false
		for i := range cur {
			if cur[i].ID == task.ID {
				cur[i] = task
				found = true
				break
			}
		}
		if !found {
			cur = append([]ftpapp.TransferTask{task}, cur...)
		}
		a.transfers.Set(cur)

		if task.Status == ftpapp.TransferCompleted {
			if task.Direction == ftpapp.TransferUpload && task.MachineID == a.activeMachineID.Peek() {
				if sid, rp := a.activeSessionID.Peek(), a.remote.path.Peek(); sid != "" && rp != "" {
					a.loadRemote(sid, rp)
				}
			} else if task.Direction == ftpapp.TransferDownload {
				if lp := a.local.path.Peek(); lp != "" {
					a.loadLocal(lp)
				}
			}
		}
	})
}

func (a *appModel) toggleSidebar() {
	hidden := !a.sidebarHidden.Peek()
	a.sidebarHidden.Set(hidden)
	w := int(a.sidebarWidth.Peek())
	go func() { _, _ = a.svc.SetSidebarState(hidden, w) }()
}

func (a *appModel) persistSidebarWidth(w float32) {
	hidden := a.sidebarHidden.Peek()
	go func() { _, _ = a.svc.SetSidebarState(hidden, int(w)) }()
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

func (a *appModel) selectFolder(machine ftpapp.Machine, folder ftpapp.PresetFolder) {
	a.activeMachineID.Set(machine.ID)
	a.activeSessionID.Set(folder.ID)
	nextFolders := maps.Clone(a.activeFolderByMachine.Peek())
	if nextFolders == nil {
		nextFolders = map[string]string{}
	}
	nextFolders[machine.ID] = folder.ID
	a.activeFolderByMachine.Set(nextFolders)
	a.activePane.Set(sideRemote)
	a.remote.loading.Set(true)
	a.remote.errText.Set("")

	// If this folder session is already connected, resume its current path; else open the preset path.
	targetPath := folder.Path
	if st, ok := a.connections.Peek()[folder.ID]; ok && st.Status == ftpapp.StatusConnected && st.CurrentPath != "" {
		targetPath = st.CurrentPath
	}

	go func() {
		res, err := a.svc.ConnectSession(context.Background(), machine.ID, folder.ID, targetPath)
		a.post(func() {
			if a.activeSessionID.Peek() != folder.ID {
				return
			}
			a.remote.loading.Set(false)
			if err != nil {
				a.remote.errText.Set(err.Error())
				a.toast(a.trfPeek("toast.connectFail", machine.Alias, err.Error()))
				if res.Listing.Path != "" {
					a.applyRemoteListing(res.Listing)
				}
				return
			}
			a.applyRemoteListing(res.Listing)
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
			a.applyRemoteListing(res)
		})
	}()
}

func (a *appModel) applyRemoteListing(res ftpapp.ListResult) {
	a.remote.path.Set(res.Path)
	a.remote.parentPath.Set(res.Parent)
	if !a.remote.editingPath.Peek() {
		a.remote.draftPath.Set(res.Path)
	}
	a.remote.entries.Set(res.Entries)
	a.remote.clearSelection()
}

func (a *appModel) disconnectSession(sessionID string) {
	go func() {
		_ = a.svc.DisconnectSession(sessionID)
		a.post(func() {
			if a.activeSessionID.Peek() == sessionID {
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
	go func() {
		_ = a.svc.DisconnectMachine(machineID)
		a.post(func() {
			if a.activeMachineID.Peek() == machineID {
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
			next := slices.DeleteFunc(slices.Clone(a.machines.Peek()), func(x ftpapp.Machine) bool { return x.ID == m.ID })
			a.machines.Set(next)
			if a.activeMachineID.Peek() == m.ID {
				a.activeMachineID.Set("")
				a.activeSessionID.Set("")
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
			a.replaceMachine(updated)
			if a.activeSessionID.Peek() == f.ID {
				a.activeSessionID.Set("")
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

func (a *appModel) openConfirm(title, message, btnLabel string, danger bool, onConfirm func()) {
	a.confirmTitle.Set(title)
	a.confirmMessage.Set(message)
	a.confirmBtnLabel.Set(btnLabel)
	a.confirmDanger.Set(danger)
	a.confirmAction = onConfirm
	a.confirmOpen.Set(true)
}

func (a *appModel) runConfirmAction() {
	fn := a.confirmAction
	a.confirmAction = nil
	a.confirmOpen.Set(false)
	if fn != nil {
		fn()
	}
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

func (a *appModel) formatConflictMessage(conflicts []string) string {
	if len(conflicts) == 1 {
		return a.trfPeek("confirm.overwriteOne", conflicts[0])
	}
	preview := conflicts
	suffix := ""
	if len(preview) > 3 {
		preview = preview[:3]
		suffix = a.trPeek("confirm.etc")
	}
	sep := "、"
	if a.language.Peek() == "en" {
		sep = ", "
	}
	return a.trfPeek("confirm.overwriteMany", len(conflicts), strings.Join(preview, sep), suffix)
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

// --- Settings & Update helpers ---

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

// --- File Operation Modals ---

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

func (a *appModel) confirmOverwrite(conflicts []string, action func()) {
	a.openConfirm(
		a.trPeek("confirm.overwriteTitle"),
		a.formatConflictMessage(conflicts),
		a.trPeek("confirm.overwriteBtn"),
		false,
		action,
	)
}

func (a *appModel) copyLocalFiles(entries []ftpapp.FileEntry) {
	a.copyEntries(sideLocal, entries)
}

func (a *appModel) anyModalOpen() bool {
	return a.machineModalOpen.Peek() ||
		a.folderModalOpen.Peek() ||
		a.settingsOpen.Peek() ||
		a.renameModalOpen.Peek() ||
		a.mkdirModalOpen.Peek() ||
		a.zipModalOpen.Peek() ||
		a.confirmOpen.Peek()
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
