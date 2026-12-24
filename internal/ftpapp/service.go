package ftpapp

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

const (
	defaultProbeInterval = 10 * time.Second
	defaultProbeTimeout  = 6 * time.Second
)

type activeSession struct {
	client  RemoteClient
	state   ConnectionState
	probing bool
}

// Service exposes all Ginkgo FTP operations to the MyGo web frontend.
type Service struct {
	store     *configStore
	transfers *transferManager

	mu       sync.RWMutex
	sessions map[string]*activeSession

	previewMu    sync.Mutex
	previewDir   string
	previewCache map[string]previewCacheEntry

	probeInterval time.Duration
	probeTimeout  time.Duration
	stopCh        chan struct{}
	closeOnce     sync.Once

	onConnection func(ConnectionState)
	dial         func(context.Context, Machine) (RemoteClient, error)
}

// ServiceOptions configures Service callbacks and persistence directory.
type ServiceOptions struct {
	ConfigDir     string
	OnConnection  func(ConnectionState)
	OnTransfer    func(TransferTask)
	Dial          func(context.Context, Machine) (RemoteClient, error)
	ProbeInterval time.Duration // defaults to 10s when 0; negative disables periodic probing
	ProbeTimeout  time.Duration // defaults to 6s when <= 0
}

// NewService initializes config storage, connection pooling, and transfer engine.
func NewService(opts ServiceOptions) (*Service, error) {
	store, err := newConfigStore(opts.ConfigDir)
	if err != nil {
		return nil, err
	}
	dialFn := opts.Dial
	if dialFn == nil {
		dialFn = dialRemote
	}
	probeInterval := opts.ProbeInterval
	if probeInterval == 0 {
		probeInterval = defaultProbeInterval
	}
	probeTimeout := opts.ProbeTimeout
	if probeTimeout <= 0 {
		probeTimeout = defaultProbeTimeout
	}
	s := &Service{
		store:         store,
		sessions:      make(map[string]*activeSession),
		probeInterval: probeInterval,
		probeTimeout:  probeTimeout,
		stopCh:        make(chan struct{}),
		onConnection:  opts.OnConnection,
		dial:          dialFn,
	}
	s.transfers = newTransferManager(3, opts.OnTransfer, s.lookupPreviewCache)
	if s.probeInterval > 0 {
		go s.healthMonitorLoop()
	}
	return s, nil
}

// Close terminates all active remote connections, ongoing transfers, and preview temp files.
func (s *Service) Close() {
	s.closeOnce.Do(func() {
		close(s.stopCh)
	})
	s.transfers.cancelAll()
	s.mu.Lock()
	sessions := s.sessions
	s.sessions = make(map[string]*activeSession)
	s.mu.Unlock()
	for _, sess := range sessions {
		if sess.client != nil {
			_ = sess.client.Close()
		}
	}
	s.cleanupPreviewCache()
}

// Bootstrap returns initial platform info, config, active connections, and transfers.
func (s *Service) Bootstrap() AppBootstrap {
	home, _ := os.UserHomeDir()
	return AppBootstrap{
		OS:          runtime.GOOS,
		HomeDir:     home,
		PathSep:     string(os.PathSeparator),
		Config:      s.store.snapshot(),
		Connections: s.GetConnections(),
		Transfers:   s.transfers.list(),
	}
}

// GetConfig returns the current persisted configuration.
func (s *Service) GetConfig() AppConfig {
	return s.store.snapshot()
}

// SetDefaultLocalDir updates the default local directory.
func (s *Service) SetDefaultLocalDir(dir string) (AppConfig, error) {
	return s.store.setDefaultLocalDir(dir)
}

// SetAppearance persists theme ("system"|"dark"|"light") and language ("zh-CN"|"zh-TW"|"en").
func (s *Service) SetAppearance(theme, language string) (AppConfig, error) {
	return s.store.setAppearance(theme, language)
}

// SetAppIcon persists the selected app icon ("default"|"dotmatrix").
func (s *Service) SetAppIcon(icon string) (AppConfig, error) {
	return s.store.setAppIcon(icon)
}

// SetCloseAction persists the window close behavior ("quit"|"tray").
func (s *Service) SetCloseAction(action string) (AppConfig, error) {
	return s.store.setCloseAction(action)
}

// SetGitHubRepo updates the GitHub repository (owner/repo) used for update checks.
func (s *Service) SetGitHubRepo(repo string) (AppConfig, error) {
	return s.store.setGitHubRepo(repo)
}

// CheckForUpdates checks GitHub Releases for a newer version than currentVersion.
func (s *Service) CheckForUpdates(ctx context.Context, currentVersion string) UpdateCheckResult {
	cfg := s.store.snapshot()
	return checkGitHubUpdates(ctx, currentVersion, cfg.GitHubRepo)
}

// ApplyUpdateAndRelaunch downloads the release package and stages in-place update + restart.
func (s *Service) ApplyUpdateAndRelaunch(ctx context.Context, downloadURL, assetName string, onProgress func(downloaded, total int64)) error {
	return ApplyUpdateAndRelaunch(ctx, downloadURL, assetName, onProgress)
}

// RefreshInstalledCLI refreshes already-installed CLI wrappers without installing missing ones.
func (s *Service) RefreshInstalledCLI() {
	RefreshInstalledCLI()
}

// GetCLIStatus returns installation status for the `gink` CLI (and WSL on Windows).
func (s *Service) GetCLIStatus() CLIStatus {
	return GetCLIStatus()
}

// InstallCLI installs the `gink` CLI wrapper for the current OS.
func (s *Service) InstallCLI() (string, error) {
	return InstallCLI()
}

// UninstallCLI removes the `gink` CLI wrapper for the current OS.
func (s *Service) UninstallCLI() error {
	return UninstallCLI()
}

// InstallWSLCLI installs the `gink` CLI wrapper inside a Windows WSL distro.
func (s *Service) InstallWSLCLI(distro string) (string, error) {
	return InstallWSLCLI(distro)
}

// UninstallWSLCLI removes the `gink` CLI wrapper inside a Windows WSL distro.
func (s *Service) UninstallWSLCLI(distro string) error {
	return UninstallWSLCLI(distro)
}

// SetSidebarState persists sidebar visibility and width.
func (s *Service) SetSidebarState(hidden bool, width int) (AppConfig, error) {
	return s.store.setSidebarState(hidden, width)
}

// AddMachine creates a new remote machine with its required alias and default preset folder.
func (s *Service) AddMachine(req AddMachineRequest) (Machine, error) {
	return s.store.addMachine(req)
}

// UpdateMachine updates a machine's connection settings and drops stale session if active.
func (s *Service) UpdateMachine(req UpdateMachineRequest) (Machine, error) {
	m, err := s.store.updateMachine(req)
	if err != nil {
		return Machine{}, err
	}
	_ = s.DisconnectMachine(req.ID)
	return m, nil
}

// DeleteMachine disconnects and removes a remote machine.
func (s *Service) DeleteMachine(machineID string) error {
	_ = s.DisconnectMachine(machineID)
	return s.store.deleteMachine(machineID)
}

// ToggleMachineCollapse persists whether a machine's preset folder list is collapsed.
func (s *Service) ToggleMachineCollapse(machineID string, collapsed bool) error {
	return s.store.toggleCollapse(machineID, collapsed)
}

// AddPresetFolder adds a new preset directory under an existing machine.
func (s *Service) AddPresetFolder(machineID, name, folderPath string) (Machine, error) {
	return s.store.addPresetFolder(machineID, name, folderPath)
}

// DeletePresetFolder removes a preset directory while enforcing at least one remains.
func (s *Service) DeletePresetFolder(machineID, folderID string) (Machine, error) {
	return s.store.deletePresetFolder(machineID, folderID)
}

// ListLocal lists files and directories at the given local path.
func (s *Service) ListLocal(dir string) (ListResult, error) {
	return listLocalDir(dir)
}

// CompleteLocalDirs returns folder path completions for local input.
func (s *Service) CompleteLocalDirs(input string, showHidden bool) []string {
	return completeLocalDirs(input, showHidden)
}

// RenameLocal renames a local file or directory.
func (s *Service) RenameLocal(oldPath, newName string) error {
	return renameLocal(oldPath, newName)
}

// DeleteLocal removes one or more local files or directories.
func (s *Service) DeleteLocal(paths []string) error {
	return deleteLocal(paths)
}

// CreateLocalDir creates a new directory under parentDir.
func (s *Service) CreateLocalDir(parentDir, name string) error {
	return createLocalDir(parentDir, name)
}

// ZipLocal compresses one or more local files/folders into a .zip archive in parentDir.
func (s *Service) ZipLocal(parentDir string, paths []string, zipName string) (string, error) {
	return zipLocal(parentDir, paths, zipName)
}

// CopyLocal copies one or more local files/folders into targetDir.
func (s *Service) CopyLocal(paths []string, targetDir string) error {
	return copyLocal(paths, targetDir)
}

// MoveLocal moves one or more local files/folders into targetDir.
func (s *Service) MoveLocal(paths []string, targetDir string) error {
	return moveLocal(paths, targetDir)
}

// CheckLocalTargetConflicts returns names of source items that already exist in targetDir.
func (s *Service) CheckLocalTargetConflicts(paths []string, targetDir string) ([]string, error) {
	return checkLocalTargetConflicts(paths, targetDir)
}

// CompleteRemoteDirs returns folder path completions for remote input on a connected session.
func (s *Service) CompleteRemoteDirs(sessionID, input string, showHidden bool) []string {
	sess := s.getSession(sessionID)
	if sess == nil || sess.client == nil || sess.state.Status != StatusConnected {
		return nil
	}
	raw := strings.ReplaceAll(strings.TrimSpace(input), "\\", "/")
	if raw == "" {
		return nil
	}
	var parentRaw, prefix string
	if strings.HasSuffix(raw, "/") {
		parentRaw = raw
		prefix = ""
	} else {
		idx := strings.LastIndex(raw, "/")
		if idx < 0 {
			return nil
		}
		parentRaw = raw[:idx+1]
		prefix = raw[idx+1:]
	}
	listing, err := sess.client.List(parentRaw)
	if err != nil {
		return nil
	}
	lowerPrefix := strings.ToLower(prefix)
	wantHidden := showHidden || strings.HasPrefix(prefix, ".")
	var matches []string
	for _, e := range listing.Entries {
		if !e.IsDir {
			continue
		}
		if !wantHidden && IsHiddenFileName(e.Name) {
			continue
		}
		if lowerPrefix != "" && !strings.HasPrefix(strings.ToLower(e.Name), lowerPrefix) {
			continue
		}
		matches = append(matches, e.Path+"/")
	}
	sort.Slice(matches, func(i, j int) bool {
		return strings.ToLower(matches[i]) < strings.ToLower(matches[j])
	})
	if len(matches) > 12 {
		matches = matches[:12]
	}
	return matches
}

// RenameRemote renames a remote file or directory on a connected session.
func (s *Service) RenameRemote(sessionID, oldPath, newName string) error {
	name := strings.TrimSpace(newName)
	if name == "" || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return errors.New("无效的名称")
	}
	sess := s.getSession(sessionID)
	if sess == nil || sess.client == nil || sess.state.Status != StatusConnected {
		return errors.New("远端机器尚未连接")
	}
	from := sess.client.ResolvePath(oldPath)
	to := path.Join(path.Dir(from), name)
	if from == to {
		return nil
	}
	if err := sess.client.Rename(from, to); err != nil {
		go s.probeSession(sessionID)
		return err
	}
	return nil
}

// DeleteRemote deletes one or more remote files or directories on a connected session.
func (s *Service) DeleteRemote(sessionID string, entries []FileEntry) error {
	sess := s.getSession(sessionID)
	if sess == nil || sess.client == nil || sess.state.Status != StatusConnected {
		return errors.New("远端机器尚未连接")
	}
	for _, e := range entries {
		if err := sess.client.Delete(e.Path, e.IsDir); err != nil {
			go s.probeSession(sessionID)
			return err
		}
	}
	return nil
}

// CreateRemoteDir creates a new directory on a connected remote session.
func (s *Service) CreateRemoteDir(sessionID, parentDir, name string) error {
	cleanName := strings.TrimSpace(name)
	if cleanName == "" || strings.ContainsAny(cleanName, `/\`) || cleanName == "." || cleanName == ".." {
		return errors.New("无效的文件夹名称")
	}
	sess := s.getSession(sessionID)
	if sess == nil || sess.client == nil || sess.state.Status != StatusConnected {
		return errors.New("远端机器尚未连接")
	}
	target := path.Join(sess.client.ResolvePath(parentDir), cleanName)
	if err := sess.client.MkdirAll(target); err != nil {
		go s.probeSession(sessionID)
		return err
	}
	return nil
}

// ZipRemote compresses one or more remote files/folders into a .zip archive in parentDir.
func (s *Service) ZipRemote(ctx context.Context, sessionID, parentDir string, entries []FileEntry, zipName string) (string, error) {
	sess := s.getSession(sessionID)
	if sess == nil || sess.client == nil || sess.state.Status != StatusConnected {
		return "", errors.New("远端机器尚未连接")
	}
	created, err := zipRemote(ctx, sess.client, parentDir, entries, zipName)
	if err != nil {
		go s.probeSession(sessionID)
	}
	return created, err
}

// CopyRemote copies one or more remote files/folders into targetDir on a connected session.
func (s *Service) CopyRemote(ctx context.Context, sessionID string, entries []FileEntry, targetDir string) error {
	sess := s.getSession(sessionID)
	if sess == nil || sess.client == nil || sess.state.Status != StatusConnected {
		return errors.New("远端机器尚未连接")
	}
	if err := copyRemote(ctx, sess.client, entries, targetDir); err != nil {
		go s.probeSession(sessionID)
		return err
	}
	return nil
}

// MoveRemote moves one or more remote files/folders into targetDir on a connected session.
func (s *Service) MoveRemote(sessionID string, entries []FileEntry, targetDir string) error {
	sess := s.getSession(sessionID)
	if sess == nil || sess.client == nil || sess.state.Status != StatusConnected {
		return errors.New("远端机器尚未连接")
	}
	if err := moveRemote(sess.client, entries, targetDir); err != nil {
		go s.probeSession(sessionID)
		return err
	}
	return nil
}

// PickLocalFolder opens the native OS directory picker dialog.
func (s *Service) PickLocalFolder(parent *mygo.Window, initialDir string) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:      parent,
		Title:       "选择本地默认文件夹",
		DefaultPath: initialDir,
		Directory:   true,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// PickLocalFile opens the native OS file picker dialog (showing hidden files for ~/.ssh keys).
func (s *Service) PickLocalFile(parent *mygo.Window, initialDir string) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:          parent,
		DefaultPath:     initialDir,
		ShowHiddenFiles: true,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// ConnectMachine connects using machineID as the session key.
func (s *Service) ConnectMachine(ctx context.Context, machineID, targetPath string) (ConnectResult, error) {
	return s.ConnectSession(ctx, machineID, machineID, targetPath)
}

// ConnectSession connects (or reuses an existing live session keyed by sessionID) and navigates to targetPath.
func (s *Service) ConnectSession(ctx context.Context, machineID, sessionID, targetPath string) (ConnectResult, error) {
	if sessionID == "" {
		sessionID = machineID
	}
	m, ok := s.store.getMachine(machineID)
	if !ok {
		return ConnectResult{}, errors.New("未找到对应机器")
	}

	var prevPath, prevHome string
	var wasPreviouslyActive bool
	prev := s.getSession(sessionID)
	if prev != nil {
		prevPath = prev.state.CurrentPath
		prevHome = prev.state.HomeDir
		if prev.state.Status == StatusConnected || prev.state.Status == StatusLost {
			wasPreviouslyActive = true
		}
	}

	if targetPath == "" {
		if prevPath != "" {
			targetPath = prevPath
		} else if len(m.Folders) > 0 {
			targetPath = m.Folders[0].Path
		}
	}

	// Reuse active connection if still healthy.
	if prev != nil && prev.client != nil && prev.state.Status == StatusConnected {
		listing, err := listRemoteWithHighlight(prev.client, targetPath)
		if err == nil {
			state := s.updateSessionPath(sessionID, listing.Path)
			return ConnectResult{Connection: state, Listing: listing}, nil
		}
		_ = prev.client.Close()
	}
	failPath := prevPath
	if failPath == "" {
		failPath = targetPath
	}
	failStatus := StatusError
	if wasPreviouslyActive {
		failStatus = StatusLost
	}

	s.setSessionState(sessionID, nil, ConnectionState{
		SessionID:   sessionID,
		MachineID:   machineID,
		Status:      StatusConnecting,
		CurrentPath: failPath,
		HomeDir:     prevHome,
	})

	client, err := s.dial(ctx, m)
	if err != nil {
		s.setSessionState(sessionID, nil, ConnectionState{
			SessionID:   sessionID,
			MachineID:   machineID,
			Status:      failStatus,
			CurrentPath: failPath,
			HomeDir:     prevHome,
			Error:       err.Error(),
		})
		return ConnectResult{}, err
	}

	listing, listErr := listRemoteWithHighlight(client, targetPath)
	if listErr != nil {
		if homeList, homeErr := client.List(client.HomeDir()); homeErr == nil {
			state := ConnectionState{
				SessionID:   sessionID,
				MachineID:   machineID,
				Status:      StatusConnected,
				CurrentPath: homeList.Path,
				HomeDir:     client.HomeDir(),
			}
			s.setSessionState(sessionID, client, state)
			return ConnectResult{Connection: state, Listing: homeList}, listErr
		}
		_ = client.Close()
		s.setSessionState(sessionID, nil, ConnectionState{
			SessionID:   sessionID,
			MachineID:   machineID,
			Status:      failStatus,
			CurrentPath: failPath,
			HomeDir:     prevHome,
			Error:       listErr.Error(),
		})
		return ConnectResult{}, listErr
	}

	state := ConnectionState{
		SessionID:   sessionID,
		MachineID:   machineID,
		Status:      StatusConnected,
		CurrentPath: listing.Path,
		HomeDir:     client.HomeDir(),
	}
	s.setSessionState(sessionID, client, state)
	return ConnectResult{Connection: state, Listing: listing}, nil
}

// DisconnectSession closes only the specified directory session without affecting other sessions.
func (s *Service) DisconnectSession(sessionID string) error {
	s.mu.Lock()
	sess, ok := s.sessions[sessionID]
	delete(s.sessions, sessionID)
	s.mu.Unlock()

	machineID := ""
	if ok && sess != nil {
		machineID = sess.state.MachineID
		if sess.client != nil {
			_ = sess.client.Close()
		}
	}
	s.emitConnection(ConnectionState{
		SessionID: sessionID,
		MachineID: machineID,
		Status:    StatusDisconnected,
	})
	return nil
}

// DisconnectMachine closes all active remote sessions belonging to machineID.
func (s *Service) DisconnectMachine(machineID string) error {
	s.mu.Lock()
	var toClose []*activeSession
	for sid, sess := range s.sessions {
		if sess != nil && (sess.state.MachineID == machineID || sid == machineID) {
			toClose = append(toClose, sess)
			delete(s.sessions, sid)
		}
	}
	s.mu.Unlock()

	for _, sess := range toClose {
		if sess.client != nil {
			_ = sess.client.Close()
		}
		s.emitConnection(ConnectionState{
			SessionID: sess.state.SessionID,
			MachineID: machineID,
			Status:    StatusDisconnected,
		})
	}
	return nil
}

// ListRemote lists files and folders at dir on a connected session (auto-connecting if needed).
func (s *Service) ListRemote(ctx context.Context, sessionID, dir string) (ListResult, error) {
	sess := s.getSession(sessionID)
	if sess == nil || sess.client == nil || sess.state.Status != StatusConnected {
		machineID := sessionID
		if sess != nil && sess.state.MachineID != "" {
			machineID = sess.state.MachineID
		}
		res, err := s.ConnectSession(ctx, machineID, sessionID, dir)
		if err != nil {
			return ListResult{}, err
		}
		return res.Listing, nil
	}

	listing, err := listRemoteWithHighlight(sess.client, dir)
	if err != nil {
		if pingErr := sess.client.Ping(); pingErr != nil {
			res, connErr := s.ConnectSession(ctx, sess.state.MachineID, sessionID, dir)
			if connErr != nil {
				return ListResult{}, connErr
			}
			return res.Listing, nil
		}
		return ListResult{}, err
	}
	s.updateSessionPath(sessionID, listing.Path)
	return listing, nil
}

func listRemoteWithHighlight(client RemoteClient, raw string) (ListResult, error) {
	listing, err := client.List(raw)
	if err == nil {
		return listing, nil
	}
	if pingErr := client.Ping(); pingErr != nil {
		return ListResult{}, err
	}
	resolvedTarget := client.ResolvePath(raw)
	directParent := path.Dir(resolvedTarget)
	cur := resolvedTarget
	for {
		parent := path.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
		if fallback, ferr := client.List(cur); ferr == nil {
			// If the typed path is an existing file directly inside this parent folder,
			// mark it for highlight in the UI.
			if cur == directParent {
				for _, e := range fallback.Entries {
					if !e.IsDir && e.Path == resolvedTarget {
						fallback.HighlightPath = e.Path
						break
					}
				}
			}
			return fallback, nil
		}
	}
	return ListResult{}, err
}

// GetConnections returns the live state of all tracked connections.
func (s *Service) GetConnections() []ConnectionState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ConnectionState, 0, len(s.sessions))
	for _, sess := range s.sessions {
		out = append(out, sess.state)
	}
	return out
}

// TestConnection dials a remote server with the given parameters and verifies access.
func (s *Service) TestConnection(ctx context.Context, req TestConnectionRequest) (string, error) {
	host := strings.TrimSpace(req.Host)
	if host == "" {
		return "", errors.New("主机地址不能为空")
	}
	proto := normalizeProtocol(req.Protocol)
	port := req.Port
	if port <= 0 {
		port = defaultPort(proto)
	}
	m := Machine{
		Protocol:   proto,
		Host:       host,
		Port:       port,
		Username:   strings.TrimSpace(req.Username),
		Password:   req.Password,
		PrivateKey: strings.TrimSpace(req.PrivateKey),
	}
	client, err := s.dial(ctx, m)
	if err != nil {
		return "", err
	}
	defer client.Close()

	target := strings.TrimSpace(req.DefaultDir)
	if target == "" {
		target = "~"
	}
	listing, err := client.List(target)
	if err != nil {
		return "", err
	}
	return listing.Path, nil
}

// CheckUploadConflicts returns names of local items that already exist in remoteDir.
func (s *Service) CheckUploadConflicts(sessionID string, localPaths []string, remoteDir string) ([]string, error) {
	sess := s.getSession(sessionID)
	if sess == nil || sess.client == nil || sess.state.Status != StatusConnected {
		return nil, errors.New("目标机器尚未连接")
	}
	listing, err := sess.client.List(remoteDir)
	if err != nil {
		go s.probeSession(sessionID)
		return nil, err
	}
	existing := make(map[string]bool, len(listing.Entries))
	for _, e := range listing.Entries {
		existing[e.Name] = true
	}
	var conflicts []string
	seen := map[string]bool{}
	for _, lp := range localPaths {
		name := filepath.Base(lp)
		if existing[name] && !seen[name] {
			seen[name] = true
			conflicts = append(conflicts, name)
		}
	}
	return conflicts, nil
}

// CheckDownloadConflicts returns names of remote items that already exist in localDir.
func (s *Service) CheckDownloadConflicts(remotePaths []string, localDir string) ([]string, error) {
	resolvedDir, err := normalizeLocalPath(localDir)
	if err != nil {
		return nil, err
	}
	var conflicts []string
	seen := map[string]bool{}
	for _, rp := range remotePaths {
		name := path.Base(strings.ReplaceAll(rp, "\\", "/"))
		if name == "" || name == "." || name == "/" || seen[name] {
			continue
		}
		if _, err := os.Stat(filepath.Join(resolvedDir, name)); err == nil {
			seen[name] = true
			conflicts = append(conflicts, name)
		}
	}
	return conflicts, nil
}

// StartUpload queues one or more local files/folders to upload to a connected remote directory.
func (s *Service) StartUpload(sessionID string, localPaths []string, remoteDir string) ([]TransferTask, error) {
	sess := s.getSession(sessionID)
	if sess == nil || sess.client == nil || sess.state.Status != StatusConnected {
		return nil, errors.New("目标机器尚未连接，请先点击左侧预设目录进行连接")
	}
	m, ok := s.store.getMachine(sess.state.MachineID)
	if !ok {
		return nil, errors.New("未找到对应机器")
	}
	return s.transfers.enqueueUpload(sessionID, m, sess.client, localPaths, remoteDir)
}

// StartDownload queues one or more remote files/folders to download to a local directory.
func (s *Service) StartDownload(sessionID string, remotePaths []string, localDir string) ([]TransferTask, error) {
	sess := s.getSession(sessionID)
	if sess == nil || sess.client == nil || sess.state.Status != StatusConnected {
		return nil, errors.New("远端机器尚未连接")
	}
	m, ok := s.store.getMachine(sess.state.MachineID)
	if !ok {
		return nil, errors.New("未找到对应机器")
	}
	return s.transfers.enqueueDownload(sessionID, m, sess.client, remotePaths, localDir)
}

// CancelTransfer cancels an active or queued transfer task.
func (s *Service) CancelTransfer(taskID string) error {
	return s.transfers.cancel(taskID)
}

// RemoveTransfer removes a single finished, canceled, or failed transfer task.
func (s *Service) RemoveTransfer(taskID string) []TransferTask {
	return s.transfers.remove(taskID)
}

// ClearFinishedTransfers removes completed, failed, and canceled transfers from the panel.
func (s *Service) ClearFinishedTransfers() []TransferTask {
	return s.transfers.clearFinished()
}

// GetTransfers returns all current transfer tasks.
func (s *Service) GetTransfers() []TransferTask {
	return s.transfers.list()
}

func (s *Service) getSession(machineID string) *activeSession {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sessions[machineID]
}

func (s *Service) setSessionState(machineID string, client RemoteClient, state ConnectionState) {
	s.mu.Lock()
	if old, ok := s.sessions[machineID]; ok && old != nil && old.client != nil && old.client != client {
		_ = old.client.Close()
	}
	s.sessions[machineID] = &activeSession{
		client: client,
		state:  state,
	}
	s.mu.Unlock()
	s.emitConnection(state)
}

func (s *Service) updateSessionPath(machineID, currentPath string) ConnectionState {
	s.mu.Lock()
	sess, ok := s.sessions[machineID]
	var state ConnectionState
	if ok && sess != nil {
		sess.state.CurrentPath = currentPath
		state = sess.state
	}
	s.mu.Unlock()
	if ok {
		s.emitConnection(state)
	}
	return state
}

func (s *Service) emitConnection(state ConnectionState) {
	if s.onConnection != nil {
		s.onConnection(state)
	}
}

func (s *Service) healthMonitorLoop() {
	ticker := time.NewTicker(s.probeInterval)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			s.ProbeSessions()
		}
	}
}

// ProbeSessions checks every currently connected remote session and transitions
// any unresponsive or closed connection to StatusLost while preserving its CurrentPath.
func (s *Service) ProbeSessions() {
	s.mu.RLock()
	var ids []string
	for sid, sess := range s.sessions {
		if sess != nil && sess.client != nil && sess.state.Status == StatusConnected && !sess.probing {
			ids = append(ids, sid)
		}
	}
	s.mu.RUnlock()

	for _, sid := range ids {
		go s.probeSession(sid)
	}
}

func (s *Service) probeSession(sessionID string) {
	s.mu.Lock()
	sess, ok := s.sessions[sessionID]
	if !ok || sess == nil || sess.client == nil || sess.state.Status != StatusConnected || sess.probing {
		s.mu.Unlock()
		return
	}
	sess.probing = true
	client := sess.client
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		if cur, ok := s.sessions[sessionID]; ok && cur != nil {
			cur.probing = false
		}
		s.mu.Unlock()
	}()

	if err := s.probeClient(client); err != nil {
		s.markSessionLost(sessionID, client, err)
	}
}

func (s *Service) probeClient(client RemoteClient) error {
	errCh := make(chan error, 1)
	go func() {
		errCh <- client.Ping()
	}()
	timer := time.NewTimer(s.probeTimeout)
	defer timer.Stop()
	select {
	case err := <-errCh:
		return err
	case <-timer.C:
		return errors.New("连接探测超时")
	case <-s.stopCh:
		return nil
	}
}

func (s *Service) markSessionLost(sessionID string, deadClient RemoteClient, cause error) {
	s.mu.Lock()
	cur, ok := s.sessions[sessionID]
	if !ok || cur == nil || cur.client != deadClient || cur.state.Status != StatusConnected {
		s.mu.Unlock()
		return
	}
	cur.client = nil
	cur.state.Status = StatusLost
	if cause != nil {
		cur.state.Error = cause.Error()
	}
	state := cur.state
	s.mu.Unlock()

	if deadClient != nil {
		go func() { _ = deadClient.Close() }()
	}
	s.emitConnection(state)
}
