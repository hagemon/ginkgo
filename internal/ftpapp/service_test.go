package ftpapp

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type memRemoteClient struct {
	mu      *sync.Mutex
	homeDir string
	dirs    map[string]bool
	files   map[string][]byte
	closed  bool
	pingErr error
}

func newMemRemoteClient(homeDir string) *memRemoteClient {
	return &memRemoteClient{
		mu:      &sync.Mutex{},
		homeDir: homeDir,
		dirs: map[string]bool{
			"/":                        true,
			homeDir:                    true,
			path.Join(homeDir, "docs"): true,
			"/deploy":                  true,
		},
		files: map[string][]byte{
			path.Join(homeDir, "readme.txt"): []byte("hello from remote"),
		},
	}
}

func (c *memRemoteClient) fork() *memRemoteClient {
	return &memRemoteClient{
		mu:      c.mu,
		homeDir: c.homeDir,
		dirs:    c.dirs,
		files:   c.files,
	}
}

func (c *memRemoteClient) HomeDir() string               { return c.homeDir }
func (c *memRemoteClient) ResolvePath(raw string) string { return resolveRemotePath(raw, c.homeDir) }

func (c *memRemoteClient) List(raw string) (ListResult, error) {
	resolved := c.ResolvePath(raw)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return ListResult{}, errors.New("closed")
	}
	if !c.dirs[resolved] {
		return ListResult{}, errors.New("not found: " + resolved)
	}
	var entries []FileEntry
	for d := range c.dirs {
		if d != resolved && path.Dir(d) == resolved {
			entries = append(entries, FileEntry{Name: path.Base(d), Path: d, IsDir: true})
		}
	}
	for f, data := range c.files {
		if path.Dir(f) == resolved {
			entries = append(entries, FileEntry{Name: path.Base(f), Path: f, IsDir: false, Size: int64(len(data))})
		}
	}
	sortFileEntries(entries)
	return ListResult{Path: resolved, Parent: remoteParent(resolved), Entries: entries}, nil
}

func (c *memRemoteClient) Stat(raw string) (FileEntry, error) {
	resolved := c.ResolvePath(raw)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dirs[resolved] {
		return FileEntry{Name: path.Base(resolved), Path: resolved, IsDir: true}, nil
	}
	if data, ok := c.files[resolved]; ok {
		return FileEntry{Name: path.Base(resolved), Path: resolved, IsDir: false, Size: int64(len(data))}, nil
	}
	return FileEntry{}, errors.New("not found")
}

func (c *memRemoteClient) MkdirAll(raw string) error {
	resolved := c.ResolvePath(raw)
	c.mu.Lock()
	defer c.mu.Unlock()
	cur := ""
	for _, seg := range bytes.Split([]byte(resolved), []byte("/")) {
		if len(seg) == 0 {
			continue
		}
		cur += "/" + string(seg)
		c.dirs[cur] = true
	}
	return nil
}

func (c *memRemoteClient) Rename(oldPath, newPath string) error {
	from := c.ResolvePath(oldPath)
	to := c.ResolvePath(newPath)
	c.mu.Lock()
	defer c.mu.Unlock()
	if data, ok := c.files[from]; ok {
		delete(c.files, from)
		c.files[to] = data
		return nil
	}
	if c.dirs[from] {
		delete(c.dirs, from)
		c.dirs[to] = true
		return nil
	}
	return errors.New("not found")
}

func (c *memRemoteClient) Delete(targetPath string, isDir bool) error {
	resolved := c.ResolvePath(targetPath)
	c.mu.Lock()
	defer c.mu.Unlock()
	if !isDir {
		delete(c.files, resolved)
		return nil
	}
	delete(c.dirs, resolved)
	prefix := resolved + "/"
	for d := range c.dirs {
		if strings.HasPrefix(d, prefix) {
			delete(c.dirs, d)
		}
	}
	for f := range c.files {
		if strings.HasPrefix(f, prefix) {
			delete(c.files, f)
		}
	}
	return nil
}

func (c *memRemoteClient) Download(ctx context.Context, remotePath string, dst io.Writer, onProgress func(written int64)) (int64, error) {
	resolved := c.ResolvePath(remotePath)
	c.mu.Lock()
	data, ok := c.files[resolved]
	c.mu.Unlock()
	if !ok {
		return 0, errors.New("not found")
	}
	return copyWithProgress(ctx, dst, bytes.NewReader(data), onProgress)
}

func (c *memRemoteClient) Upload(ctx context.Context, remotePath string, src io.Reader) error {
	resolved := c.ResolvePath(remotePath)
	var buf bytes.Buffer
	if _, err := copyWithProgress(ctx, &buf, src, nil); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dirs[path.Dir(resolved)] = true
	c.files[resolved] = buf.Bytes()
	return nil
}

func (c *memRemoteClient) Ping() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return errors.New("closed")
	}
	return c.pingErr
}
func (c *memRemoteClient) Close() error {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	return nil
}

func TestMachineValidationAndMinOneFolder(t *testing.T) {
	cfgDir := t.TempDir()
	svc, err := NewService(ServiceOptions{ConfigDir: cfgDir})
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	if _, err := svc.AddMachine(AddMachineRequest{Host: "1.2.3.4", DefaultDir: "~", FolderName: "主目录"}); err == nil {
		t.Fatal("expected error when alias is empty")
	}
	if _, err := svc.AddMachine(AddMachineRequest{Alias: "dev", Host: "1.2.3.4", DefaultDir: "~", FolderName: ""}); err == nil {
		t.Fatal("expected error when folderName is empty")
	}
	if _, err := svc.AddMachine(AddMachineRequest{Alias: "dev", Host: "1.2.3.4", DefaultDir: "", FolderName: "主目录"}); err == nil {
		t.Fatal("expected error when defaultDir is empty")
	}

	m, err := svc.AddMachine(AddMachineRequest{
		Alias:      "生产机",
		Protocol:   ProtocolFTP,
		Host:       "10.0.0.2",
		DefaultDir: "~",
		FolderName: "用户目录",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Folders) != 1 || m.Folders[0].Path != "~" || m.Folders[0].Name != "用户目录" {
		t.Fatalf("unexpected initial folders: %+v", m.Folders)
	}

	// Deleting the only folder must fail.
	if _, err := svc.DeletePresetFolder(m.ID, m.Folders[0].ID); err == nil {
		t.Fatal("expected error when deleting the last preset folder")
	}

	// Adding preset folder without display name must fail.
	if _, err := svc.AddPresetFolder(m.ID, "", "/deploy"); err == nil {
		t.Fatal("expected error when preset folder display name is empty")
	}

	// Adding a second folder then deleting one succeeds; deleting the remaining one fails again.
	m, err = svc.AddPresetFolder(m.ID, "部署目录", "/deploy")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Folders) != 2 {
		t.Fatalf("expected 2 folders, got %d", len(m.Folders))
	}
	m, err = svc.DeletePresetFolder(m.ID, m.Folders[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Folders) != 1 {
		t.Fatalf("expected 1 folder, got %d", len(m.Folders))
	}
	if _, err := svc.DeletePresetFolder(m.ID, m.Folders[0].ID); err == nil {
		t.Fatal("expected error when deleting final remaining folder")
	}

	// Same alias + same IP merges new directory into the existing machine instead of creating a duplicate.
	merged, err := svc.AddMachine(AddMachineRequest{
		Alias:      "生产机",
		Protocol:   ProtocolFTP,
		Host:       "10.0.0.2",
		DefaultDir: "/logs",
		FolderName: "日志",
	})
	if err != nil {
		t.Fatal(err)
	}
	if merged.ID != m.ID || len(merged.Folders) != 2 {
		t.Fatalf("expected merge into existing machine %q with 2 folders, got id=%q folders=%d", m.ID, merged.ID, len(merged.Folders))
	}

	// Same alias + different IP creates a distinct new machine (duplicate aliases allowed).
	diffIP, err := svc.AddMachine(AddMachineRequest{
		Alias:      "生产机",
		Protocol:   ProtocolFTP,
		Host:       "10.0.0.9",
		DefaultDir: "~",
		FolderName: "主目录",
	})
	if err != nil {
		t.Fatal(err)
	}
	if diffIP.ID == m.ID {
		t.Fatal("expected distinct machine when alias matches but host/IP differs")
	}
	if len(svc.GetConfig().Machines) != 2 {
		t.Fatalf("expected 2 machines total, got %d", len(svc.GetConfig().Machines))
	}
	// Clean up extra machine & folder so reload assertions below match cleanly.
	if err := svc.DeleteMachine(diffIP.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DeletePresetFolder(m.ID, merged.Folders[1].ID); err != nil {
		t.Fatal(err)
	}

	// Appearance persistence (Theme + Language).
	if _, err := svc.SetAppearance("dark", "zh-TW"); err != nil {
		t.Fatal(err)
	}

	// Reload from disk to verify persistence.
	svc2, err := NewService(ServiceOptions{ConfigDir: cfgDir})
	if err != nil {
		t.Fatal(err)
	}
	defer svc2.Close()
	cfg := svc2.GetConfig()
	if len(cfg.Machines) != 1 || cfg.Machines[0].Alias != "生产机" || len(cfg.Machines[0].Folders) != 1 {
		t.Fatalf("persisted config mismatch: %+v", cfg)
	}
	if cfg.Theme != "dark" || cfg.Language != "zh-TW" {
		t.Fatalf("persisted appearance mismatch: theme=%q lang=%q", cfg.Theme, cfg.Language)
	}
}

func TestMultiRemoteConnectionsTransfersAndFileOps(t *testing.T) {
	cfgDir := t.TempDir()
	localDir := t.TempDir()
	localFile := filepath.Join(localDir, "upload.txt")
	payload := []byte("ginkgo drag and drop transfer test payload")
	if err := os.WriteFile(localFile, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(localDir, "alpha"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(localDir, ".hidden_dir"), 0o755); err != nil {
		t.Fatal(err)
	}

	remotes := map[string]*memRemoteClient{
		"10.0.0.1": newMemRemoteClient("/home/alice"),
		"10.0.0.2": newMemRemoteClient("/home/bob"),
		"10.0.0.3": newMemRemoteClient("/home/probe"),
	}

	doneCh := make(chan TransferTask, 16)
	svc, err := NewService(ServiceOptions{
		ConfigDir: cfgDir,
		Dial: func(_ context.Context, m Machine) (RemoteClient, error) {
			return remotes[m.Host].fork(), nil
		},
		OnTransfer: func(task TransferTask) {
			if task.Status == TransferCompleted || task.Status == TransferFailed {
				doneCh <- task
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	// Local path fallback: typing a file path or non-existent subpath lands on nearest existing directory.
	fallbackLocal, err := svc.ListLocal(localFile)
	if err != nil || fallbackLocal.Path != localDir {
		t.Fatalf("expected file path to fall back to %q, got %q (err=%v)", localDir, fallbackLocal.Path, err)
	}
	fallbackLocal2, err := svc.ListLocal(filepath.Join(localDir, "does", "not", "exist.dmg"))
	if err != nil || fallbackLocal2.Path != localDir {
		t.Fatalf("expected missing subpath to fall back to %q, got %q (err=%v)", localDir, fallbackLocal2.Path, err)
	}

	// Local dir completion filters hidden dirs by default.
	comps := svc.CompleteLocalDirs(localDir+string(os.PathSeparator), false)
	if len(comps) != 1 || !strings.HasSuffix(comps[0], "alpha"+string(os.PathSeparator)) {
		t.Fatalf("unexpected local completions: %v", comps)
	}
	compsAll := svc.CompleteLocalDirs(localDir+string(os.PathSeparator), true)
	if len(compsAll) != 2 {
		t.Fatalf("expected 2 completions with showHidden=true, got %v", compsAll)
	}

	// Local mkdir, rename, delete.
	if err := svc.CreateLocalDir(localDir, "sub"); err != nil {
		t.Fatal(err)
	}
	if err := svc.RenameLocal(filepath.Join(localDir, "sub"), "sub2"); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteLocal([]string{filepath.Join(localDir, "sub2")}); err != nil {
		t.Fatal(err)
	}

	m1, err := svc.AddMachine(AddMachineRequest{Alias: "Machine A", Host: "10.0.0.1", DefaultDir: "~", FolderName: "主目录"})
	if err != nil {
		t.Fatal(err)
	}
	m2, err := svc.AddMachine(AddMachineRequest{Alias: "Machine B", Host: "10.0.0.2", DefaultDir: "~", FolderName: "主目录"})
	if err != nil {
		t.Fatal(err)
	}

	// Connect both machines simultaneously.
	res1, err := svc.ConnectMachine(context.Background(), m1.ID, "~")
	if err != nil {
		t.Fatal(err)
	}
	res2, err := svc.ConnectMachine(context.Background(), m2.ID, "~")
	if err != nil {
		t.Fatal(err)
	}
	if res1.Listing.Path != "/home/alice" || res2.Listing.Path != "/home/bob" {
		t.Fatalf("unexpected resolved home paths: %q, %q", res1.Listing.Path, res2.Listing.Path)
	}

	// Remote path fallback: typing a remote file path or missing subpath lands on nearest existing remote dir.
	fallbackRemote, err := svc.ListRemote(context.Background(), m1.ID, "/home/alice/readme.txt")
	if err != nil || fallbackRemote.Path != "/home/alice" {
		t.Fatalf("expected remote file path to fall back to /home/alice, got %q (err=%v)", fallbackRemote.Path, err)
	}
	fallbackRemote2, err := svc.ListRemote(context.Background(), m1.ID, "/home/alice/docs/missing/foo.dmg")
	if err != nil || fallbackRemote2.Path != "/home/alice/docs" {
		t.Fatalf("expected remote missing subpath to fall back to /home/alice/docs, got %q (err=%v)", fallbackRemote2.Path, err)
	}

	// Remote completion.
	rcomps := svc.CompleteRemoteDirs(m1.ID, "/home/alice/d", false)
	if len(rcomps) != 1 || rcomps[0] != "/home/alice/docs/" {
		t.Fatalf("unexpected remote completions: %v", rcomps)
	}

	// Remote rename & delete.
	if err := svc.CreateRemoteDir(m1.ID, "/home/alice", "tmp"); err != nil {
		t.Fatal(err)
	}
	if err := svc.RenameRemote(m1.ID, "/home/alice/tmp", "tmp2"); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteRemote(m1.ID, []FileEntry{{Path: "/home/alice/tmp2", IsDir: true}}); err != nil {
		t.Fatal(err)
	}

	// TestConnection verifies remote connectivity without persisting.
	resolvedHome, err := svc.TestConnection(context.Background(), TestConnectionRequest{
		Protocol:   ProtocolFTP,
		Host:       "10.0.0.3",
		DefaultDir: "~",
	})
	if err != nil || resolvedHome != "/home/probe" {
		t.Fatalf("expected TestConnection to resolve /home/probe, got %q (err=%v)", resolvedHome, err)
	}

	// Upload conflict check before & after uploading.
	noConf, err := svc.CheckUploadConflicts(m1.ID, []string{localFile}, "/home/alice")
	if err != nil || len(noConf) != 0 {
		t.Fatalf("expected no upload conflicts yet, got %v (err=%v)", noConf, err)
	}

	// Upload local file to Machine A and remove individually via RemoveTransfer.
	uploadTasks, err := svc.StartUpload(m1.ID, []string{localFile}, "/home/alice")
	if err != nil {
		t.Fatal(err)
	}
	select {
	case finished := <-doneCh:
		if finished.Status != TransferCompleted {
			t.Fatalf("upload failed: %+v", finished)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for upload")
	}
	// Now uploading the same filename must report a conflict.
	upConf, err := svc.CheckUploadConflicts(m1.ID, []string{localFile}, "/home/alice")
	if err != nil || len(upConf) != 1 || upConf[0] != "upload.txt" {
		t.Fatalf("expected upload conflict for upload.txt, got %v (err=%v)", upConf, err)
	}
	// Download conflict check against existing local file.
	dlConf, err := svc.CheckDownloadConflicts([]string{"/home/alice/upload.txt"}, localDir)
	if err != nil || len(dlConf) != 1 || dlConf[0] != "upload.txt" {
		t.Fatalf("expected download conflict for upload.txt, got %v (err=%v)", dlConf, err)
	}
	if rem := svc.RemoveTransfer(uploadTasks[0].ID); len(rem) != 0 {
		t.Fatalf("expected 0 transfers after individual RemoveTransfer, got %d", len(rem))
	}

	// Per-folder independent sessions on the SAME machine: disconnecting folder 1 leaves folder 2 connected!
	m1, err = svc.AddPresetFolder(m1.ID, "部署", "/deploy")
	if err != nil {
		t.Fatal(err)
	}
	f1, f2 := m1.Folders[0], m1.Folders[1]
	if _, err := svc.ConnectSession(context.Background(), m1.ID, f1.ID, f1.Path); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ConnectSession(context.Background(), m1.ID, f2.ID, f2.Path); err != nil {
		t.Fatal(err)
	}
	if err := svc.DisconnectSession(f1.ID); err != nil {
		t.Fatal(err)
	}
	// f2 must STILL be connected and listable while f1 is disconnected.
	foundF2 := false
	for _, st := range svc.GetConnections() {
		if st.SessionID == f1.ID {
			t.Fatal("expected f1 session to be removed after DisconnectSession(f1)")
		}
		if st.SessionID == f2.ID && st.Status == StatusConnected {
			foundF2 = true
		}
	}
	if !foundF2 {
		t.Fatal("expected f2 session on same machine to remain connected")
	}

	// Update check with no GitHub repo returns latest cleanly without hitting network.
	if _, err := svc.SetGitHubRepo(""); err != nil {
		t.Fatal(err)
	}
	upd := svc.CheckForUpdates(context.Background(), "0.1.0")
	if upd.HasUpdate || !strings.Contains(upd.Message, "最新") {
		t.Fatalf("unexpected update check result: %+v", upd)
	}

	// Local in-place ZIP creation (multi-select: file + folder).
	subFile := filepath.Join(localDir, "alpha", "nested.txt")
	if err := os.WriteFile(subFile, []byte("nested-zip-data"), 0o644); err != nil {
		t.Fatal(err)
	}
	zipLocalPath, err := svc.ZipLocal(localDir, []string{localFile, filepath.Join(localDir, "alpha")}, "bundle")
	if err != nil {
		t.Fatalf("ZipLocal failed: %v", err)
	}
	if filepath.Base(zipLocalPath) != "bundle.zip" {
		t.Fatalf("expected auto .zip suffix, got %q", zipLocalPath)
	}
	zr, err := zip.OpenReader(zipLocalPath)
	if err != nil {
		t.Fatalf("failed to open created local zip: %v", err)
	}
	localZipNames := map[string]bool{}
	for _, f := range zr.File {
		localZipNames[f.Name] = true
	}
	_ = zr.Close()
	if !localZipNames["upload.txt"] || !localZipNames["alpha/nested.txt"] {
		t.Fatalf("missing expected entries in local zip: %v", localZipNames)
	}
	if _, err := svc.ZipLocal(localDir, []string{localFile}, "bundle.zip"); err == nil {
		t.Fatal("expected error when target zip already exists")
	}

	// Remote in-place ZIP creation on connected session f2.
	remotes["10.0.0.1"].files["/deploy/a.txt"] = []byte("remote-a")
	remotes["10.0.0.1"].dirs["/deploy/sub"] = true
	remotes["10.0.0.1"].files["/deploy/sub/b.txt"] = []byte("remote-b")
	remoteZipPath, err := svc.ZipRemote(context.Background(), f2.ID, "/deploy", []FileEntry{
		{Name: "a.txt", Path: "/deploy/a.txt", IsDir: false},
		{Name: "sub", Path: "/deploy/sub", IsDir: true},
	}, "remote_pack")
	if err != nil {
		t.Fatalf("ZipRemote failed: %v", err)
	}
	if remoteZipPath != "/deploy/remote_pack.zip" {
		t.Fatalf("unexpected remote zip path: %q", remoteZipPath)
	}
	rawRemoteZip, ok := remotes["10.0.0.1"].files[remoteZipPath]
	if !ok || len(rawRemoteZip) == 0 {
		t.Fatal("expected remote zip bytes uploaded to remote server")
	}
	rzr, err := zip.NewReader(bytes.NewReader(rawRemoteZip), int64(len(rawRemoteZip)))
	if err != nil {
		t.Fatalf("failed to read uploaded remote zip: %v", err)
	}
	remoteZipNames := map[string]bool{}
	for _, f := range rzr.File {
		remoteZipNames[f.Name] = true
	}
	if !remoteZipNames["a.txt"] || !remoteZipNames["sub/b.txt"] {
		t.Fatalf("missing expected entries in remote zip: %v", remoteZipNames)
	}
}

func TestHealthProbeDetectsDisconnectAndReconnectsLastDir(t *testing.T) {
	cfgDir := t.TempDir()
	baseRemote := newMemRemoteClient("/home/alice")
	baseRemote.dirs["/home/alice/projects"] = true
	baseRemote.files["/home/alice/projects/app.go"] = []byte("package main")

	var mu sync.Mutex
	var currentClient *memRemoteClient
	var dialFail bool
	lostCh := make(chan ConnectionState, 4)

	svc, err := NewService(ServiceOptions{
		ConfigDir:     cfgDir,
		ProbeInterval: 40 * time.Millisecond,
		ProbeTimeout:  500 * time.Millisecond,
		OnConnection: func(st ConnectionState) {
			if st.Status == StatusLost {
				select {
				case lostCh <- st:
				default:
				}
			}
		},
		Dial: func(_ context.Context, _ Machine) (RemoteClient, error) {
			mu.Lock()
			defer mu.Unlock()
			if dialFail {
				return nil, errors.New("server still down")
			}
			c := baseRemote.fork()
			currentClient = c
			return c, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	m, err := svc.AddMachine(AddMachineRequest{
		Alias:      "prod",
		Protocol:   ProtocolSFTP,
		Host:       "10.0.0.9",
		DefaultDir: "~",
		FolderName: "主目录",
	})
	if err != nil {
		t.Fatal(err)
	}
	folderID := m.Folders[0].ID

	// Connect to preset '~', then navigate to a deeper subdirectory.
	if _, err := svc.ConnectSession(context.Background(), m.ID, folderID, m.Folders[0].Path); err != nil {
		t.Fatalf("initial connect failed: %v", err)
	}
	if _, err := svc.ListRemote(context.Background(), folderID, "/home/alice/projects"); err != nil {
		t.Fatalf("ListRemote subdirectory failed: %v", err)
	}

	// Simulate server dropping idle connection; 40ms probe should emit StatusLost preserving '/home/alice/projects'.
	mu.Lock()
	c := currentClient
	mu.Unlock()
	c.mu.Lock()
	c.pingErr = errors.New("connection reset by peer")
	c.mu.Unlock()

	select {
	case st := <-lostCh:
		if st.SessionID != folderID {
			t.Fatalf("expected sessionID %q, got %q", folderID, st.SessionID)
		}
		if st.Status != StatusLost {
			t.Fatalf("expected StatusLost, got %q", st.Status)
		}
		if st.CurrentPath != "/home/alice/projects" {
			t.Fatalf("expected preserved CurrentPath '/home/alice/projects', got %q", st.CurrentPath)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for health probe to detect lost connection")
	}

	// Failed reconnect must preserve StatusLost and CurrentPath so user can retry.
	mu.Lock()
	dialFail = true
	mu.Unlock()
	if _, err := svc.ConnectSession(context.Background(), m.ID, folderID, "/home/alice/projects"); err == nil {
		t.Fatal("expected reconnect to fail while server is down")
	}
	conns := svc.GetConnections()
	if len(conns) != 1 || conns[0].Status != StatusLost || conns[0].CurrentPath != "/home/alice/projects" {
		t.Fatalf("expected StatusLost at '/home/alice/projects' after failed reconnect, got %+v", conns)
	}

	// Server recovers -> reconnecting with empty or preserved path lands on '/home/alice/projects', NOT '~'.
	mu.Lock()
	dialFail = false
	mu.Unlock()
	res, err := svc.ConnectSession(context.Background(), m.ID, folderID, "")
	if err != nil {
		t.Fatalf("reconnect failed: %v", err)
	}
	if res.Connection.Status != StatusConnected {
		t.Fatalf("expected StatusConnected after reconnect, got %q", res.Connection.Status)
	}
	if res.Listing.Path != "/home/alice/projects" {
		t.Fatalf("expected reconnect to stay in '/home/alice/projects', got %q", res.Listing.Path)
	}
}

func TestCloseActionPersistence(t *testing.T) {
	cfgDir := t.TempDir()
	svc, err := NewService(ServiceOptions{ConfigDir: cfgDir, ProbeInterval: -1})
	if err != nil {
		t.Fatal(err)
	}
	if got := svc.GetConfig().CloseAction; got != "quit" {
		t.Fatalf("expected default CloseAction='quit', got %q", got)
	}
	if cfg, err := svc.SetCloseAction("tray"); err != nil || cfg.CloseAction != "tray" {
		t.Fatalf("SetCloseAction('tray') failed: cfg=%+v err=%v", cfg, err)
	}
	svc.Close()

	// Re-open store from disk and verify persistence.
	svc2, err := NewService(ServiceOptions{ConfigDir: cfgDir, ProbeInterval: -1})
	if err != nil {
		t.Fatal(err)
	}
	defer svc2.Close()
	if got := svc2.GetConfig().CloseAction; got != "tray" {
		t.Fatalf("expected persisted CloseAction='tray', got %q", got)
	}
	if cfg, err := svc2.SetCloseAction("invalid"); err != nil || cfg.CloseAction != "quit" {
		t.Fatalf("expected invalid CloseAction to normalize to 'quit', got %q err=%v", cfg.CloseAction, err)
	}
}

func TestNavigateToFilePathHighlightsExistingFile(t *testing.T) {
	cfgDir := t.TempDir()
	localDir := t.TempDir()
	localFile := filepath.Join(localDir, "report.pdf")
	if err := os.WriteFile(localFile, []byte("pdf"), 0o644); err != nil {
		t.Fatal(err)
	}

	remote := newMemRemoteClient("/home/dev")
	remote.files["/home/dev/docs/spec.md"] = []byte("# spec")

	svc, err := NewService(ServiceOptions{
		ConfigDir:     cfgDir,
		ProbeInterval: -1,
		Dial: func(_ context.Context, _ Machine) (RemoteClient, error) {
			return remote.fork(), nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	// Local existing file -> jumps to parent folder and highlights the file.
	lres, err := svc.ListLocal(localFile)
	if err != nil {
		t.Fatalf("ListLocal(file) failed: %v", err)
	}
	if lres.Path != localDir || lres.HighlightPath != localFile {
		t.Fatalf("expected local Path=%q HighlightPath=%q, got Path=%q HighlightPath=%q", localDir, localFile, lres.Path, lres.HighlightPath)
	}

	// Local non-existent path -> jumps to nearest existing ancestor with no highlight.
	lmissing, err := svc.ListLocal(filepath.Join(localDir, "missing.txt"))
	if err != nil {
		t.Fatalf("ListLocal(missing) failed: %v", err)
	}
	if lmissing.Path != localDir || lmissing.HighlightPath != "" {
		t.Fatalf("expected local fallback Path=%q with empty HighlightPath, got Path=%q HighlightPath=%q", localDir, lmissing.Path, lmissing.HighlightPath)
	}

	// Remote existing file -> jumps to parent folder and highlights the file.
	m, err := svc.AddMachine(AddMachineRequest{
		Alias:      "srv",
		Protocol:   ProtocolSFTP,
		Host:       "10.0.0.1",
		DefaultDir: "~",
		FolderName: "主目录",
	})
	if err != nil {
		t.Fatal(err)
	}
	fid := m.Folders[0].ID
	if _, err := svc.ConnectSession(context.Background(), m.ID, fid, "~"); err != nil {
		t.Fatal(err)
	}
	rres, err := svc.ListRemote(context.Background(), fid, "/home/dev/docs/spec.md")
	if err != nil {
		t.Fatalf("ListRemote(file) failed: %v", err)
	}
	if rres.Path != "/home/dev/docs" || rres.HighlightPath != "/home/dev/docs/spec.md" {
		t.Fatalf("expected remote Path='/home/dev/docs' HighlightPath='/home/dev/docs/spec.md', got Path=%q HighlightPath=%q", rres.Path, rres.HighlightPath)
	}

	// Remote non-existent file -> jumps to parent folder with empty HighlightPath.
	rmissing, err := svc.ListRemote(context.Background(), fid, "/home/dev/docs/nope.md")
	if err != nil {
		t.Fatalf("ListRemote(missing) failed: %v", err)
	}
	if rmissing.Path != "/home/dev/docs" || rmissing.HighlightPath != "" {
		t.Fatalf("expected remote fallback Path='/home/dev/docs' with empty HighlightPath, got Path=%q HighlightPath=%q", rmissing.Path, rmissing.HighlightPath)
	}
}

type blockingTransferClient struct {
	*memRemoteClient
	started   chan struct{}
	unblocked chan struct{}
}

func (c *blockingTransferClient) Upload(ctx context.Context, _ string, _ io.Reader) error {
	select {
	case c.started <- struct{}{}:
	default:
	}
	<-ctx.Done()
	close(c.unblocked)
	return ctx.Err()
}

func TestCancelRunningTransferImmediateAndClean(t *testing.T) {
	cfgDir := t.TempDir()
	localDir := t.TempDir()
	bigFile := filepath.Join(localDir, "video.mp4")
	if err := os.WriteFile(bigFile, bytes.Repeat([]byte("a"), 4096), 0o644); err != nil {
		t.Fatal(err)
	}

	bc := &blockingTransferClient{
		memRemoteClient: newMemRemoteClient("/home/dev"),
		started:         make(chan struct{}, 1),
		unblocked:       make(chan struct{}),
	}
	canceledCh := make(chan TransferTask, 4)

	svc, err := NewService(ServiceOptions{
		ConfigDir:     cfgDir,
		ProbeInterval: -1,
		OnTransfer: func(task TransferTask) {
			if task.Status == TransferCanceled {
				select {
				case canceledCh <- task:
				default:
				}
			}
		},
		Dial: func(_ context.Context, _ Machine) (RemoteClient, error) {
			return bc, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	m, err := svc.AddMachine(AddMachineRequest{
		Alias:      "srv",
		Protocol:   ProtocolSFTP,
		Host:       "10.0.0.1",
		DefaultDir: "~",
		FolderName: "主目录",
	})
	if err != nil {
		t.Fatal(err)
	}
	fid := m.Folders[0].ID
	if _, err := svc.ConnectSession(context.Background(), m.ID, fid, "~"); err != nil {
		t.Fatal(err)
	}

	tasks, err := svc.StartUpload(fid, []string{bigFile}, "/home/dev")
	if err != nil || len(tasks) != 1 {
		t.Fatalf("StartUpload failed: tasks=%v err=%v", tasks, err)
	}
	select {
	case <-bc.started:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for upload to start")
	}

	if err := svc.CancelTransfer(tasks[0].ID); err != nil {
		t.Fatalf("CancelTransfer failed: %v", err)
	}

	select {
	case st := <-canceledCh:
		if st.ID != tasks[0].ID || st.Status != TransferCanceled {
			t.Fatalf("unexpected canceled task: %+v", st)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("expected immediate TransferCanceled event after CancelTransfer")
	}

	select {
	case <-bc.unblocked:
	case <-time.After(2 * time.Second):
		t.Fatal("expected blocked Upload ctx to be canceled")
	}
}
