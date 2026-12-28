package uiapp

import (
	"maps"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"ginkgo/internal/ftpapp"
	"ginkgo/internal/platform"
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

// appModel owns all reactive UI state and bridges to internal/ftpapp.Service.
type appModel struct {
	svc *ftpapp.Service

	mu   sync.Mutex
	win  *mygo.Window
	ctx  *ui.Context
	tray *mygo.Tray

	// Config & sidebar signals
	defaultLocalDir *ui.Signal[string]
	githubRepo      *ui.Signal[string]
	themeMode       *ui.Signal[string]
	language        *ui.Signal[string]
	appIcon         *ui.Signal[string]
	closeAction     *ui.Signal[string]
	sidebarHidden   *ui.Signal[bool]
	sidebarWidth    *ui.Signal[float32]
	machines        *ui.Signal[[]ftpapp.Machine]

	// Live remote connection & transfer signals (connections keyed by sessionID = folder.ID)
	connections           *ui.Signal[map[string]ftpapp.ConnectionState]
	transfers             *ui.Signal[[]ftpapp.TransferTask]
	transferCollapsed     *ui.Signal[bool]
	activeMachineID       *ui.Signal[string]
	activeSessionID       *ui.Signal[string]
	remoteLoadedSession   *ui.Signal[string]
	activeFolderByMachine *ui.Signal[map[string]string]
	sessionLocalDirs      map[string]string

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
	revealLocalFn  func(path string) error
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
	closeAction := boot.Config.CloseAction
	if closeAction != "tray" {
		closeAction = "quit"
	}

	m := &appModel{
		svc:                   svc,
		defaultLocalDir:       ui.NewSignal(boot.Config.DefaultLocalDir),
		githubRepo:            ui.NewSignal(boot.Config.GitHubRepo),
		themeMode:             ui.NewSignal(theme),
		language:              ui.NewSignal(lang),
		appIcon:               ui.NewSignal(iconName),
		closeAction:           ui.NewSignal(closeAction),
		sidebarHidden:         ui.NewSignal(boot.Config.SidebarHidden),
		sidebarWidth:          ui.NewSignal(w),
		machines:              ui.NewSignalFunc(boot.Config.Machines, nil),
		connections:           ui.NewSignalFunc(connMap, nil),
		transfers:             ui.NewSignalFunc(boot.Transfers, nil),
		transferCollapsed:     ui.NewSignal(false),
		activeMachineID:       ui.NewSignal(""),
		activeSessionID:       ui.NewSignal(""),
		remoteLoadedSession:   ui.NewSignal(""),
		activeFolderByMachine: ui.NewSignalFunc(map[string]string{}, nil),
		sessionLocalDirs:      map[string]string{},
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

		zipModalOpen:   ui.NewSignal(false),
		zipName:        ui.NewSignal(""),
		zipError:       ui.NewSignal(""),
		zipRunning:     ui.NewSignal(false),
		copyFilesFn:    mygo.Clipboard.WriteFiles,
		readFilesFn:    mygo.Clipboard.ReadFiles,
		openPreviewFn:  platform.OpenPreviewFile,
		revealLocalFn:  mygo.Shell.RevealItem,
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
	a.syncTray()
	go func() { _, _ = a.svc.SetAppearance(mode, lang) }()
}

func (a *appModel) setCloseAction(action string) {
	if action != "tray" {
		action = "quit"
	}
	a.closeAction.Set(action)
	a.syncTray()
	go func() { _, _ = a.svc.SetCloseAction(action) }()
}

func (a *appModel) trayIconBytes() []byte {
	name := a.appIcon.Peek()
	if runtime.GOOS != "darwin" {
		if tight := getTightLogoPNG(name); len(tight) > 0 {
			return tight
		}
	}
	if name == "dotmatrix" && len(logoDotMatrixPNG) > 0 {
		return logoDotMatrixPNG
	}
	return logoPNG
}

func (a *appModel) buildTrayMenu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{
			ID:    "open",
			Label: a.trPeek("tray.open"),
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) { a.showMainWindow() },
		},
		mygo.Separator(),
		{
			ID:    "quit",
			Label: a.trPeek("tray.quit"),
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) { a.quitApp() },
		},
	})
}

func (a *appModel) buildDockMenu() *mygo.Menu {
	// macOS automatically appends "Quit" at the bottom of the Dock right-click menu.
	return mygo.NewMenu([]*mygo.MenuItem{
		{
			ID:    "open",
			Label: a.trPeek("tray.open"),
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) { a.showMainWindow() },
		},
	})
}

func (a *appModel) syncTray() {
	a.mu.Lock()
	hasWin := a.win != nil
	existing := a.tray
	a.mu.Unlock()
	if !hasWin {
		return
	}

	// On macOS, keep the app solely in the Dock (never add a top menu bar icon).
	if runtime.GOOS == "darwin" {
		if existing != nil {
			a.destroyTray()
		}
		if a.closeAction.Peek() == "tray" {
			mygo.App.Dock.SetMenu(a.buildDockMenu())
		} else {
			mygo.App.Dock.SetMenu(nil)
		}
		return
	}

	if a.closeAction.Peek() != "tray" {
		a.destroyTray()
		return
	}

	icon := a.trayIconBytes()
	menu := a.buildTrayMenu()
	if existing == nil {
		t, err := mygo.NewTray(mygo.TrayOptions{
			ID:      "ginkgo",
			Icon:    icon,
			ToolTip: "Ginkgo",
			Menu:    menu,
		})
		if err != nil {
			return
		}
		if len(icon) > 0 && runtime.GOOS != "windows" {
			_ = t.SetIconSize(icon, false, 20, 20)
		}
		t.OnClick(func() { a.showMainWindow() })
		a.mu.Lock()
		if a.tray == nil {
			a.tray = t
		} else {
			t.Destroy()
		}
		a.mu.Unlock()
		return
	}

	existing.SetMenu(menu)
	if len(icon) > 0 {
		if runtime.GOOS == "windows" {
			_ = existing.SetIcon(icon, false)
		} else {
			_ = existing.SetIconSize(icon, false, 20, 20)
		}
	}
}

func (a *appModel) destroyTray() {
	a.mu.Lock()
	t := a.tray
	a.tray = nil
	a.mu.Unlock()
	if t != nil {
		t.Destroy()
	}
}

func (a *appModel) showMainWindow() {
	a.mu.Lock()
	win := a.win
	a.mu.Unlock()
	if win == nil {
		return
	}
	if win.IsMinimized() {
		win.Restore()
	}
	mygo.App.Show()
	win.Show()
	win.Focus()
}

func (a *appModel) quitApp() {
	a.destroyTray()
	mygo.App.Quit()
}

func (a *appModel) setAppIcon(name string) {
	if name != "dotmatrix" {
		name = "default"
	}
	a.appIcon.Set(name)
	a.applySystemAppIcon(name, true)
	a.syncTray()
	go func() { _, _ = a.svc.SetAppIcon(name) }()
}

func (a *appModel) applySystemAppIcon(name string, updateBundle bool) {
	a.mu.Lock()
	win := a.win
	a.mu.Unlock()
	if win == nil {
		return
	}
	winIcon := logoPNG
	if name == "dotmatrix" {
		winIcon = logoDotMatrixPNG
	}
	if runtime.GOOS == "windows" {
		if tight := getTightLogoPNG(name); len(tight) > 0 {
			winIcon = tight
		}
	}
	if name == "dotmatrix" {
		_ = mygo.App.Dock.SetIcon(logoDotMatrixPNG)
		_ = win.SetIcon(winIcon)
		if updateBundle {
			platform.SetAppBundleIcon(logoDotMatrixPNG)
		}
		return
	}
	_ = mygo.App.Dock.SetIcon(nil)
	_ = win.SetIcon(winIcon)
	if updateBundle {
		platform.SetAppBundleIcon(nil)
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
		if key == a.activeSessionID.Peek() && state.Status == ftpapp.StatusLost {
			a.remote.clearCompletions()
			a.remote.editingPath.Set(false)
			if p := a.remote.path.Peek(); p != "" {
				a.remote.draftPath.Set(p)
			}
		}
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

func (a *appModel) anyModalOpen() bool {
	return a.machineModalOpen.Peek() ||
		a.folderModalOpen.Peek() ||
		a.settingsOpen.Peek() ||
		a.renameModalOpen.Peek() ||
		a.mkdirModalOpen.Peek() ||
		a.zipModalOpen.Peek() ||
		a.confirmOpen.Peek()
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

func (a *appModel) confirmOverwrite(conflicts []string, action func()) {
	a.openConfirm(
		a.trPeek("confirm.overwriteTitle"),
		a.formatConflictMessage(conflicts),
		a.trPeek("confirm.overwriteBtn"),
		false,
		action,
	)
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
