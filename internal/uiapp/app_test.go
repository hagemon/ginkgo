package uiapp

import (
	"os"
	"path/filepath"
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
	// General tab is active by default and shows version row.
	if _, ok := tt.Find("当前版本 v" + appVersion); !ok {
		t.Fatalf("expected single-row current version label v%s in General settings tab", appVersion)
	}
	// When an update is detected, the row switches to "检测到新版本 vX" + "立即更新", and dismissing restores it.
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
	if _, ok := tt.Find("立即更新"); !ok {
		t.Fatal("expected '立即更新' button when update is available")
	}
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
