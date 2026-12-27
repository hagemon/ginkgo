package uiapp

import (
	"context"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"ginkgo/internal/ftpapp"
)

func TestNativeUIWorkflows(t *testing.T) {
	cfgDir := t.TempDir()
	localDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(localDir, "hello.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, ".secret"), []byte("hidden"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "~$draft.docx"), []byte("lock"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "~WRL0001.tmp"), []byte("tmp"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc, err := ftpapp.NewService(ftpapp.ServiceOptions{ConfigDir: cfgDir})
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	if _, err := svc.SetDefaultLocalDir(localDir); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMachine(ftpapp.AddMachineRequest{
		Alias:      "测试服务器",
		Protocol:   ftpapp.ProtocolSFTP,
		Host:       "127.0.0.1",
		DefaultDir: "~",
		FolderName: "主目录",
	}); err != nil {
		t.Fatal(err)
	}

	app := newAppModel(svc)
	var copiedPaths []string
	app.copyFilesFn = func(paths ...string) error {
		copiedPaths = append([]string(nil), paths...)
		return nil
	}
	revealedCh := make(chan string, 1)
	app.revealLocalFn = func(p string) error {
		revealedCh <- p
		return nil
	}
	tt := ui.NewTester(app.view, 1180, 760)
	defer tt.Close()
	tt.Frame()

	// Verify machine, folder, and normal file render; hidden dotfile is hidden by default.
	if _, ok := tt.Find("测试服务器"); !ok {
		t.Fatal("expected machine alias in sidebar")
	}
	helloBox, ok := tt.Find("hello.txt")
	if !ok {
		t.Fatal("expected local file in left pane")
	}
	if _, ok := tt.Find(".secret"); ok {
		t.Fatal("expected hidden file .secret to be hidden by default")
	}
	if _, ok := tt.Find("~$draft.docx"); ok {
		t.Fatal("expected Office lock file ~$draft.docx to be hidden by default")
	}
	if _, ok := tt.Find("~WRL0001.tmp"); ok {
		t.Fatal("expected temp file ~WRL0001.tmp to be hidden by default")
	}

	// Clicking a file selects it; clicking blank space below it clears selection.
	tt.Press(ui.Point{X: helloBox.X + 10, Y: helloBox.Y + helloBox.H/2}, 0)
	tt.Release(ui.Point{X: helloBox.X + 10, Y: helloBox.Y + helloBox.H/2})
	tt.Frame()
	if app.local.selected.PeekLen() != 1 {
		t.Fatalf("expected 1 selected file after clicking hello.txt, got %d", app.local.selected.PeekLen())
	}
	blankPt := ui.Point{X: helloBox.X + 20, Y: helloBox.Y + 260}
	tt.Press(blankPt, 0)
	tt.Release(blankPt)
	tt.Frame()
	if app.local.selected.PeekLen() != 0 {
		t.Fatalf("expected clicking blank area to clear selection, still selected %d", app.local.selected.PeekLen())
	}

	// Copy local file action writes file paths to clipboard callback.
	helloEntry := ftpapp.FileEntry{Name: "hello.txt", Path: filepath.Join(localDir, "hello.txt")}
	app.copyLocalFiles([]ftpapp.FileEntry{helloEntry})
	tt.Frame()
	if len(copiedPaths) != 1 || copiedPaths[0] != helloEntry.Path {
		t.Fatalf("expected copiedPaths=[%q], got %v", helloEntry.Path, copiedPaths)
	}

	// Right-clicking a local file shows '打开文件所在目录' and reveals it in OS file manager.
	if err := tt.RightClick("hello.txt"); err != nil {
		t.Fatalf("failed to right-click hello.txt: %v", err)
	}
	if err := tt.ChooseMenuItem("打开文件所在目录"); err != nil {
		t.Fatalf("failed to choose reveal local item menu: %v", err)
	}
	select {
	case got := <-revealedCh:
		if got != helloEntry.Path {
			t.Fatalf("expected revealed path %q, got %q", helloEntry.Path, got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for revealLocalFn to be invoked")
	}

	// Open & submit ZIP modal creates hello.zip in place.
	app.openZipModal(sideLocal, []ftpapp.FileEntry{helloEntry})
	tt.Frame()
	if !app.zipModalOpen.Peek() || app.zipName.Peek() != "hello.zip" {
		t.Fatalf("expected zip modal open with default hello.zip, got open=%v name=%q", app.zipModalOpen.Peek(), app.zipName.Peek())
	}
	app.submitZip()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if !app.zipModalOpen.Peek() {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if _, err := os.Stat(filepath.Join(localDir, "hello.zip")); err != nil {
		t.Fatalf("expected hello.zip to be created in place, err=%v", err)
	}

	// Toggle hidden files on local pane -> .secret becomes visible.
	if err := tt.Click("显示隐藏文件"); err != nil {
		t.Fatalf("failed to toggle hidden files: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find(".secret"); !ok {
		t.Fatal("expected hidden file .secret to appear after enabling showHidden")
	}
	if _, ok := tt.Find("~$draft.docx"); !ok {
		t.Fatal("expected ~$draft.docx to appear after enabling showHidden")
	}
	if _, ok := tt.Find("~WRL0001.tmp"); !ok {
		t.Fatal("expected ~WRL0001.tmp to appear after enabling showHidden")
	}

	// Clicking '...' ('更多') on machine opens floating menu; clicking '删除' asks for confirmation.
	if err := tt.Hover("测试服务器"); err != nil {
		t.Fatalf("failed to hover machine header: %v", err)
	}
	tt.Frame()
	if err := tt.Click("更多"); err != nil {
		t.Fatalf("failed to click more button: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("编辑"); !ok {
		t.Fatal("expected floating menu with '编辑' after clicking '...' button")
	}
	if err := tt.Click("删除"); err != nil {
		t.Fatalf("failed to click delete machine: %v", err)
	}
	tt.Frame()
	if !app.confirmOpen.Peek() {
		t.Fatal("expected delete machine to open confirmation dialog")
	}
	if len(app.machines.Peek()) != 1 {
		t.Fatal("machine must not be deleted before confirmation")
	}
	app.confirmOpen.Set(false)
	tt.Frame()

	// Cmd/Ctrl+B toggles sidebar hidden & visible.
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Advance(300 * time.Millisecond)
	if !app.sidebarHidden.Peek() {
		t.Fatal("expected Cmd+B to hide sidebar")
	}
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Advance(300 * time.Millisecond)
	if app.sidebarHidden.Peek() {
		t.Fatal("expected second Cmd+B to show sidebar")
	}

	// Cmd/Ctrl+Shift+G focuses path bar, and accepting completion puts caret at the very end.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyG)
	tt.Frame()
	if !app.local.editingPath.Peek() {
		t.Fatal("expected Cmd+Shift+G to focus local path bar")
	}
	completedPath := localDir + string(os.PathSeparator) + "sub" + string(os.PathSeparator)
	app.acceptCompletion(app.local, completedPath)
	tt.Frame()
	s0, s1 := app.local.pathInput.TextSelection()
	wantEnd := utf8.RuneCountInString(completedPath)
	if s0 != wantEnd || s1 != wantEnd {
		t.Fatalf("expected caret at end (%d,%d), got (%d,%d)", wantEnd, wantEnd, s0, s1)
	}

	// Settings gear button opens Kero-style sidebar Settings modal (General + Appearance + CLI tabs).
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("failed to click settings button: %v", err)
	}
	tt.Frame()
	if !app.settingsOpen.Peek() {
		t.Fatal("expected settings modal to open")
	}
	// General tab is active by default and shows close-action setting (default quit) + version row.
	if app.closeAction.Peek() != "quit" {
		t.Fatalf("expected default closeAction='quit', got %q", app.closeAction.Peek())
	}
	if _, ok := tt.Find("关闭窗口时"); !ok {
		t.Fatal("expected '关闭窗口时' setting in General settings tab")
	}
	hideLabel := "最小化到托盘"
	if runtime.GOOS == "darwin" {
		hideLabel = "最小化到 Dock"
	}
	if err := tt.Click(hideLabel); err != nil {
		t.Fatalf("failed to click minimize-to-tray/dock option: %v", err)
	}
	tt.Frame()
	if app.closeAction.Peek() != "tray" {
		t.Fatalf("expected closeAction='tray' after clicking option, got %q", app.closeAction.Peek())
	}
	trayMenu := app.buildTrayMenu()
	if items := trayMenu.Items(); len(items) != 3 || items[0].Label != "打开 Ginkgo" || items[2].Label != "退出" {
		t.Fatalf("unexpected tray menu items: %+v", items)
	}
	dockMenu := app.buildDockMenu()
	if items := dockMenu.Items(); len(items) != 1 || items[0].Label != "打开 Ginkgo" {
		t.Fatalf("unexpected dock menu items: %+v", items)
	}
	if err := tt.Click("直接退出"); err != nil {
		t.Fatalf("failed to click quit-on-close option: %v", err)
	}
	tt.Frame()
	if app.closeAction.Peek() != "quit" {
		t.Fatalf("expected closeAction='quit' after switching back, got %q", app.closeAction.Peek())
	}
	if _, ok := tt.Find("当前版本 v" + appVersion); !ok {
		t.Fatalf("expected single-row current version label v%s in General settings tab", appVersion)
	}
	chkBox, ok := tt.Find("检查更新")
	if !ok {
		t.Fatal("expected '检查更新' button in General settings tab")
	}
	// Simulate checking -> update available -> installing -> dismissed.
	app.updateChecking.Set(true)
	tt.Frame()
	app.updateChecking.Set(false)
	app.updateResult.Set(ftpapp.UpdateCheckResult{
		Checked:        true,
		HasUpdate:      true,
		CurrentVersion: appVersion,
		LatestVersion:  "0.9.0",
		DownloadURL:    "https://example.com/ginkgo.dmg",
	})
	tt.Frame()
	if _, ok := tt.Find("检测到新版本 v0.9.0"); !ok {
		t.Fatal("expected '检测到新版本 v0.9.0' when update is available")
	}
	updBtnBox, ok := tt.Find("立即更新")
	if !ok {
		t.Fatal("expected '立即更新' button when update is available")
	}
	dismissBox, ok := tt.Find("暂不更新")
	if !ok {
		t.Fatal("expected '暂不更新' dismiss button when update is available")
	}
	// Right edge of the update controls must stay flush with the idle check button,
	// and the update button width must match the idle 4-char button (no phantom spinner gap).
	if diff := (dismissBox.X + dismissBox.W) - (chkBox.X + chkBox.W); diff < -1 || diff > 1 {
		t.Fatalf("expected update row right edge aligned with idle button: dismissRight=%.2f chkRight=%.2f", dismissBox.X+dismissBox.W, chkBox.X+chkBox.W)
	}
	if diff := updBtnBox.W - chkBox.W; diff < -2 || diff > 2 {
		t.Fatalf("expected update button width to match 4-char check button without phantom left gap: upd=%.2f chk=%.2f", updBtnBox.W, chkBox.W)
	}
	// While installing, the button aligns flush right and renders a visible high-contrast white spinner
	// to the left of the progress label (instead of invisible accent-on-accent pixels).
	app.updateInstalling.Set(true)
	app.updateProgress.Set(42)
	tt.Frame()
	instBtnBox, ok := tt.Find("立即更新")
	if !ok {
		t.Fatal("expected update button during install")
	}
	instTxtBox, ok := tt.Find("下载中 42%")
	if !ok {
		t.Fatal("expected '下载中 42%' label during install")
	}
	if diff := (instBtnBox.X + instBtnBox.W) - (chkBox.X + chkBox.W); diff < -1 || diff > 1 {
		t.Fatalf("expected installing button right edge aligned: instRight=%.2f chkRight=%.2f", instBtnBox.X+instBtnBox.W, chkBox.X+chkBox.W)
	}
	img := tt.Image()
	brightSpinnerPixels := 0
	for y := int(instBtnBox.Y) + 4; y < int(instBtnBox.Y+instBtnBox.H)-4; y++ {
		for x := int(instBtnBox.X) + 8; x < int(instTxtBox.X)-2; x++ {
			c := img.RGBAAt(x, y)
			// White spinner head over blue button yields high red/green channel (> 200),
			// whereas the old blue-on-blue spinner stayed below ~185 in red/green.
			if c.R > 210 && c.G > 215 && c.B > 235 {
				brightSpinnerPixels++
			}
		}
	}
	if brightSpinnerPixels < 8 {
		t.Fatalf("expected visible white pixel spinner inside accent update button, found only %d bright pixels", brightSpinnerPixels)
	}
	app.updateInstalling.Set(false)
	app.updateProgress.Set(0)
	tt.Frame()
	if err := tt.Click("暂不更新"); err != nil {
		t.Fatalf("failed to dismiss update prompt: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("当前版本 v" + appVersion); !ok {
		t.Fatal("expected version row to revert after dismissing update")
	}
	// Switch to Appearance tab in settings sidebar.
	if err := tt.Click("外观"); err != nil {
		t.Fatalf("failed to click Appearance tab: %v", err)
	}
	tt.Frame()
	// Switch theme to Dark immediately.
	if err := tt.Click("深色"); err != nil {
		t.Fatalf("failed to click dark theme button: %v", err)
	}
	tt.Frame()
	if app.themeMode.Peek() != "dark" {
		t.Fatalf("expected themeMode=dark, got %q", app.themeMode.Peek())
	}
	// Switch app icon to Dot Matrix immediately.
	if err := tt.Click("点阵"); err != nil {
		t.Fatalf("failed to click dot-matrix icon card: %v", err)
	}
	tt.Frame()
	if app.appIcon.Peek() != "dotmatrix" {
		t.Fatalf("expected appIcon=dotmatrix, got %q", app.appIcon.Peek())
	}
	// Switch language to English -> labels translate live.
	app.language.Set("en")
	tt.Frame()
	if _, ok := tt.Find("Dot Matrix"); !ok {
		t.Fatal("expected Settings UI to translate live to English")
	}
	// Switch to Traditional Chinese -> labels translate live.
	app.language.Set("zh-TW")
	tt.Frame()
	if _, ok := tt.Find("點陣"); !ok {
		t.Fatal("expected Settings UI to translate live to Traditional Chinese")
	}
	// Switch to CLI tab in settings sidebar.
	if err := tt.Click("CLI"); err != nil {
		t.Fatalf("failed to click CLI tab: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("gink . mini:~"); !ok {
		t.Fatal("expected CLI command examples in CLI settings tab")
	}

	// Switch back to Simplified Chinese for remaining checks.
	app.language.Set("zh-CN")
	tt.Frame()
	app.settingsOpen.Set(false)
	tt.Frame()

	// Clicking '+' opens Add Machine modal with '测试连接' button beside submit.
	if err := tt.Click("添加机器"); err != nil {
		t.Fatalf("failed to click add machine button: %v", err)
	}
	tt.Frame()
	if !app.machineModalOpen.Peek() {
		t.Fatal("expected add machine dialog to open")
	}
	if _, ok := tt.Find("测试连接"); !ok {
		t.Fatal("expected '测试连接' button in add machine modal")
	}
	app.machineModalOpen.Set(false)
	tt.Frame()

	// Transfer panel: collapse, expand, and individual clear button on completed task.
	app.transfers.Set([]ftpapp.TransferTask{{
		ID:           "t1",
		Direction:    ftpapp.TransferUpload,
		MachineID:    "m1",
		MachineAlias: "测试服务器",
		FileName:     "hello.txt",
		TotalBytes:   1024,
		Transferred:  1024,
		Percent:      100,
		Status:       ftpapp.TransferCompleted,
	}})
	tt.Advance(300 * time.Millisecond)
	if _, ok := tt.Find("传输队列"); !ok {
		t.Fatal("expected transfer panel header")
	}
	if err := tt.Click("收起传输面板"); err != nil {
		t.Fatalf("failed to collapse transfer panel: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	if !app.transferCollapsed.Peek() {
		t.Fatal("expected transfer panel to collapse")
	}
	if err := tt.Click("展开传输面板"); err != nil {
		t.Fatalf("failed to expand transfer panel: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	if app.transferCollapsed.Peek() {
		t.Fatal("expected transfer panel to expand")
	}
	if _, ok := tt.Find("清除"); !ok {
		t.Fatal("expected individual clear button on completed transfer row")
	}

	// Verify zero reactive bugs.
	if untracked := tt.Untracked(); len(untracked) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", untracked)
	}
	if static := tt.StaticEffects(); len(static) > 0 {
		t.Fatalf("unexpected static effects: %v", static)
	}
}

type fakeUIRemoteClient struct {
	mu           sync.Mutex
	homeDir      string
	pingErr      error
	closed       bool
	blockUpload  bool
	uploadStarts chan struct{}
}

func (c *fakeUIRemoteClient) HomeDir() string { return c.homeDir }
func (c *fakeUIRemoteClient) ResolvePath(raw string) string {
	if raw == "" || raw == "~" {
		return c.homeDir
	}
	return path.Clean(raw)
}
func (c *fakeUIRemoteClient) List(raw string) (ftpapp.ListResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return ftpapp.ListResult{}, errors.New("closed")
	}
	p := c.ResolvePath(raw)
	switch p {
	case "/home/dev":
		return ftpapp.ListResult{
			Path:   "/home/dev",
			Parent: "/home",
			Entries: []ftpapp.FileEntry{
				{Name: "sub", Path: "/home/dev/sub", IsDir: true},
				{Name: "root.txt", Path: "/home/dev/root.txt", Size: 12},
			},
		}, nil
	case "/home/dev/sub":
		return ftpapp.ListResult{
			Path:   "/home/dev/sub",
			Parent: "/home/dev",
			Entries: []ftpapp.FileEntry{
				{Name: "nested.log", Path: "/home/dev/sub/nested.log", Size: 64},
			},
		}, nil
	default:
		return ftpapp.ListResult{}, errors.New("not found")
	}
}
func (c *fakeUIRemoteClient) Stat(string) (ftpapp.FileEntry, error) {
	return ftpapp.FileEntry{}, errors.New("not implemented")
}
func (c *fakeUIRemoteClient) MkdirAll(string) error       { return nil }
func (c *fakeUIRemoteClient) Rename(string, string) error { return nil }
func (c *fakeUIRemoteClient) Delete(string, bool) error   { return nil }
func (c *fakeUIRemoteClient) Download(context.Context, string, io.Writer, func(int64)) (int64, error) {
	return 0, errors.New("not implemented")
}
func (c *fakeUIRemoteClient) Upload(ctx context.Context, _ string, _ io.Reader) error {
	c.mu.Lock()
	block := c.blockUpload
	ch := c.uploadStarts
	c.mu.Unlock()
	if ch != nil {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	if block {
		<-ctx.Done()
		return ctx.Err()
	}
	return nil
}
func (c *fakeUIRemoteClient) Ping() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return errors.New("closed")
	}
	return c.pingErr
}
func (c *fakeUIRemoteClient) Close() error {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	return nil
}

func TestRemoteDisconnectBlurAndReconnectToLastDir(t *testing.T) {
	cfgDir := t.TempDir()
	localDir := t.TempDir()

	var mu sync.Mutex
	var activeClient *fakeUIRemoteClient
	var app *appModel

	svc, err := ftpapp.NewService(ftpapp.ServiceOptions{
		ConfigDir:     cfgDir,
		ProbeInterval: 40 * time.Millisecond,
		ProbeTimeout:  500 * time.Millisecond,
		OnConnection: func(st ftpapp.ConnectionState) {
			if app != nil {
				app.onConnectionEvent(st)
			}
		},
		OnTransfer: func(task ftpapp.TransferTask) {
			if app != nil {
				app.onTransferEvent(task)
			}
		},
		Dial: func(_ context.Context, _ ftpapp.Machine) (ftpapp.RemoteClient, error) {
			mu.Lock()
			defer mu.Unlock()
			c := &fakeUIRemoteClient{homeDir: "/home/dev"}
			activeClient = c
			return c, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	if _, err := svc.SetDefaultLocalDir(localDir); err != nil {
		t.Fatal(err)
	}
	m, err := svc.AddMachine(ftpapp.AddMachineRequest{
		Alias:      "远程主机",
		Protocol:   ftpapp.ProtocolSFTP,
		Host:       "10.0.0.5",
		DefaultDir: "/home/dev",
		FolderName: "主目录",
	})
	if err != nil {
		t.Fatal(err)
	}
	folder := m.Folders[0]

	app = newAppModel(svc)
	tt := ui.NewTester(app.view, 1180, 760)
	defer tt.Close()
	tt.Frame()

	waitUntil := func(desc string, cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			tt.Frame()
			if cond() {
				return
			}
			time.Sleep(15 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s", desc)
	}

	// 1. Connect to preset folder '/home/dev', then navigate into '/home/dev/sub'.
	app.selectFolder(m, folder)
	waitUntil("initial connect", func() bool {
		return app.remote.path.Peek() == "/home/dev" && app.remoteConnectedPeek()
	})
	app.loadRemote(folder.ID, "/home/dev/sub")
	waitUntil("navigate to /home/dev/sub", func() bool {
		_, ok := tt.Find("nested.log")
		return app.remote.path.Peek() == "/home/dev/sub" && ok
	})

	// 2. Simulate server disconnect -> health probe turns status into StatusLost.
	mu.Lock()
	c := activeClient
	mu.Unlock()
	c.mu.Lock()
	c.pingErr = errors.New("EOF")
	c.mu.Unlock()

	waitUntil("StatusLost and reconnect overlay", func() bool {
		st := app.connections.Peek()[folder.ID]
		_, hasTitle := tt.Find("连接已断开")
		_, hasBtn := tt.Find("重新连接")
		return st.Status == ftpapp.StatusLost && hasTitle && hasBtn
	})
	if _, ok := tt.Find("/home/dev/sub"); !ok {
		t.Fatal("expected reconnect overlay to display user's final stayed path '/home/dev/sub'")
	}

	// 3. Click '重新连接' -> must reconnect to '/home/dev/sub' (NOT sidebar preset '/home/dev').
	if err := tt.Click("重新连接"); err != nil {
		t.Fatalf("failed to click reconnect button: %v", err)
	}
	waitUntil("reconnected to /home/dev/sub", func() bool {
		st := app.connections.Peek()[folder.ID]
		_, hasOverlay := tt.Find("连接已断开")
		_, hasNested := tt.Find("nested.log")
		return st.Status == ftpapp.StatusConnected && !hasOverlay && hasNested && app.remote.path.Peek() == "/home/dev/sub"
	})

	// 4. Typing an existing file path on local & remote jumps to its parent folder and highlights that file.
	localFile := filepath.Join(localDir, "pickme.txt")
	if err := os.WriteFile(localFile, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.loadLocal(localFile)
	waitUntil("local file path highlighted", func() bool {
		return app.local.path.Peek() == localDir &&
			app.local.draftPath.Peek() == localDir &&
			app.local.selected.PeekHas(localFile) &&
			app.local.selected.PeekLen() == 1
	})

	app.loadRemote(folder.ID, "/home/dev/root.txt")
	waitUntil("remote file path highlighted", func() bool {
		return app.remote.path.Peek() == "/home/dev" &&
			app.remote.draftPath.Peek() == "/home/dev" &&
			app.remote.selected.PeekHas("/home/dev/root.txt") &&
			app.remote.selected.PeekLen() == 1
	})

	// 5. Double-clicking a download task jumps left pane to local dir and highlights file;
	//    double-clicking an upload task jumps right pane to remote dir and highlights file.
	dlSubDir := filepath.Join(localDir, "dl")
	if err := os.MkdirAll(dlSubDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dlFile := filepath.Join(dlSubDir, "downloaded.bin")
	if err := os.WriteFile(dlFile, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.transfers.Set([]ftpapp.TransferTask{
		{
			ID:           "dl1",
			Direction:    ftpapp.TransferDownload,
			SessionID:    folder.ID,
			MachineID:    m.ID,
			MachineAlias: m.Alias,
			FileName:     "downloaded.bin",
			SourcePath:   "/home/dev/downloaded.bin",
			TargetPath:   dlFile,
			Status:       ftpapp.TransferCompleted,
		},
		{
			ID:           "up1",
			Direction:    ftpapp.TransferUpload,
			SessionID:    folder.ID,
			MachineID:    m.ID,
			MachineAlias: m.Alias,
			FileName:     "nested.log",
			SourcePath:   localFile,
			TargetPath:   "/home/dev/sub/nested.log",
			Status:       ftpapp.TransferCompleted,
		},
	})
	tt.Advance(300 * time.Millisecond)

	dlBox, ok := tt.Find("downloaded.bin")
	if !ok {
		t.Fatal("expected download task row in transfer panel")
	}
	dlPt := ui.Point{X: dlBox.X + 8, Y: dlBox.Y + dlBox.H/2}
	tt.ClickCount(dlPt, 1)
	tt.ClickCount(dlPt, 2)
	waitUntil("double-click download reveals local file", func() bool {
		return app.local.path.Peek() == dlSubDir &&
			app.local.selected.PeekHas(dlFile) &&
			app.local.selected.PeekLen() == 1
	})

	upBox, ok := tt.Find("nested.log")
	if !ok {
		t.Fatal("expected upload task row in transfer panel")
	}
	upPt := ui.Point{X: upBox.X + 8, Y: upBox.Y + upBox.H/2}
	tt.ClickCount(upPt, 1)
	tt.ClickCount(upPt, 2)
	waitUntil("double-click upload reveals remote file", func() bool {
		return app.remote.path.Peek() == "/home/dev/sub" &&
			app.remote.selected.PeekHas("/home/dev/sub/nested.log") &&
			app.remote.selected.PeekLen() == 1
	})

	// 6. Clicking Cancel button on an active running transfer cancels it immediately in UI.
	mu.Lock()
	activeClient.mu.Lock()
	activeClient.blockUpload = true
	activeClient.uploadStarts = make(chan struct{}, 1)
	startedCh := activeClient.uploadStarts
	activeClient.mu.Unlock()
	mu.Unlock()

	app.transfers.Set([]ftpapp.TransferTask{})
	tt.Frame()
	if _, err := svc.StartUpload(folder.ID, []string{localFile}, "/home/dev/sub"); err != nil {
		t.Fatalf("StartUpload failed: %v", err)
	}
	select {
	case <-startedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for running upload")
	}
	tt.Advance(300 * time.Millisecond)
	waitUntil("cancel button visible for running transfer", func() bool {
		_, ok := tt.Find("取消")
		return ok
	})
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("failed to click cancel button on running transfer: %v", err)
	}
	waitUntil("running transfer switches to canceled", func() bool {
		tasks := app.transfers.Peek()
		_, hasCanceled := tt.Find("已取消")
		return len(tasks) > 0 && tasks[0].Status == ftpapp.TransferCanceled && hasCanceled
	})

	if untracked := tt.Untracked(); len(untracked) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", untracked)
	}
	if static := tt.StaticEffects(); len(static) > 0 {
		t.Fatalf("unexpected static effects: %v", static)
	}
}

func TestSessionInheritsAndRemembersLocalDir(t *testing.T) {
	cfgDir := t.TempDir()
	baseLocal := t.TempDir()
	dirX := filepath.Join(baseLocal, "dirX")
	dirY := filepath.Join(baseLocal, "dirY")
	dirZ := filepath.Join(baseLocal, "dirZ")
	for _, d := range []string{dirX, dirY, dirZ} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	var app *appModel
	svc, err := ftpapp.NewService(ftpapp.ServiceOptions{
		ConfigDir:     cfgDir,
		ProbeInterval: -1,
		OnConnection: func(st ftpapp.ConnectionState) {
			if app != nil {
				app.onConnectionEvent(st)
			}
		},
		Dial: func(_ context.Context, _ ftpapp.Machine) (ftpapp.RemoteClient, error) {
			return &fakeUIRemoteClient{homeDir: "/home/dev"}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	if _, err := svc.SetDefaultLocalDir(dirX); err != nil {
		t.Fatal(err)
	}
	m, err := svc.AddMachine(ftpapp.AddMachineRequest{
		Alias:      "会话主机",
		Protocol:   ftpapp.ProtocolSFTP,
		Host:       "10.0.0.8",
		DefaultDir: "/home/dev",
		FolderName: "目录A",
	})
	if err != nil {
		t.Fatal(err)
	}
	m, err = svc.AddPresetFolder(m.ID, "目录B", "/home/dev/sub")
	if err != nil {
		t.Fatal(err)
	}
	folderA := m.Folders[0]
	folderB := m.Folders[1]

	app = newAppModel(svc)
	tt := ui.NewTester(app.view, 1180, 760)
	defer tt.Close()
	tt.Frame()

	waitUntil := func(desc string, cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			tt.Frame()
			if cond() {
				return
			}
			time.Sleep(15 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s (local=%q remote=%q)", desc, app.local.path.Peek(), app.remote.path.Peek())
	}

	// Start at local dir X.
	if app.local.path.Peek() != dirX {
		t.Fatalf("expected initial local dir %q, got %q", dirX, app.local.path.Peek())
	}

	// 1. Connect to A (new session): inherits X, then user navigates local pane to Y.
	app.selectFolder(m, folderA)
	waitUntil("connect A", func() bool {
		return app.activeSessionID.Peek() == folderA.ID && app.remote.path.Peek() == "/home/dev" && app.remoteConnectedPeek()
	})
	if app.local.path.Peek() != dirX {
		t.Fatalf("expected session A to inherit dirX %q, got %q", dirX, app.local.path.Peek())
	}
	app.loadLocal(dirY)
	waitUntil("local navigate to Y on session A", func() bool {
		return app.local.path.Peek() == dirY
	})

	// 2. Connect to B (new session): inherits current local dir Y, then user navigates local pane to Z.
	app.selectFolder(m, folderB)
	waitUntil("connect B", func() bool {
		return app.activeSessionID.Peek() == folderB.ID && app.remote.path.Peek() == "/home/dev/sub" && app.remoteConnectedPeek()
	})
	if app.local.path.Peek() != dirY {
		t.Fatalf("expected new session B to inherit dirY %q, got %q", dirY, app.local.path.Peek())
	}
	app.loadLocal(dirZ)
	waitUntil("local navigate to Z on session B", func() bool {
		return app.local.path.Peek() == dirZ
	})

	// 3. Switch back to A -> left pane restores Y; switch back to B -> left pane restores Z.
	app.selectFolder(m, folderA)
	waitUntil("switch back to A restores dirY", func() bool {
		return app.activeSessionID.Peek() == folderA.ID && app.local.path.Peek() == dirY && app.remote.path.Peek() == "/home/dev"
	})
	app.selectFolder(m, folderB)
	waitUntil("switch back to B restores dirZ", func() bool {
		return app.activeSessionID.Peek() == folderB.ID && app.local.path.Peek() == dirZ && app.remote.path.Peek() == "/home/dev/sub"
	})

	// 4. Disconnect A, then open A again while currently at Z -> new session A inherits Z!
	app.disconnectSession(folderA.ID)
	waitUntil("A disconnected", func() bool {
		st := app.connections.Peek()[folderA.ID]
		return st.Status == ftpapp.StatusDisconnected
	})
	app.selectFolder(m, folderA)
	waitUntil("fresh session A inherits current dirZ", func() bool {
		return app.activeSessionID.Peek() == folderA.ID && app.remoteConnectedPeek() && app.local.path.Peek() == dirZ
	})

	if untracked := tt.Untracked(); len(untracked) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", untracked)
	}
	if static := tt.StaticEffects(); len(static) > 0 {
		t.Fatalf("unexpected static effects: %v", static)
	}
}
