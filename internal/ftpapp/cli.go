package ftpapp

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// CLIOpenTarget represents a resolved request from the `gink` CLI.
type CLIOpenTarget struct {
	LocalPath string `json:"localPath,omitempty"`
	MachineID string `json:"machineId,omitempty"`
	FolderID  string `json:"folderId,omitempty"`
}

// AmbiguousMachineError is returned when multiple saved machines share the same alias.
// Interactive CLI sessions can let the user pick one with arrow keys.
type AmbiguousMachineError struct {
	Alias      string
	FolderSpec string
	HasFolder  bool
	Matches    []Machine
}

func (e *AmbiguousMachineError) Error() string {
	ips := make([]string, 0, len(e.Matches))
	for _, m := range e.Matches {
		ips = append(ips, m.Host)
	}
	return fmt.Sprintf("找到多台名为 %q 的机器 (IP: %s)，请用 %s@<IP> 指定", e.Alias, strings.Join(ips, ", "), e.Alias)
}

// ResolveFolderForMachine resolves an optional preset folder name/path under a chosen machine.
func ResolveFolderForMachine(m Machine, folderSpec string, hasFolder bool) (string, error) {
	if len(m.Folders) == 0 {
		return "", fmt.Errorf("机器 %q 下没有可用预设目录", m.Alias)
	}
	if !hasFolder || strings.TrimSpace(folderSpec) == "" {
		return m.Folders[0].ID, nil
	}
	folderSpec = strings.TrimSpace(folderSpec)
	for _, f := range m.Folders {
		if strings.TrimSpace(f.Name) == folderSpec {
			return f.ID, nil
		}
	}
	for _, f := range m.Folders {
		if strings.TrimSpace(f.Path) == folderSpec {
			return f.ID, nil
		}
	}
	return "", fmt.Errorf("机器 %q 下未找到目录 %q", m.Alias, folderSpec)
}

// ResolveCLITarget parses and validates `gink` CLI arguments against saved config:
//   - gink .           -> localPath only
//   - gink . mini      -> localPath + machine alias "mini" default folder
//   - gink . mini:~    -> localPath + machine alias "mini" folder named (or path) "~"
//
// When multiple machines share the same alias, the error lists their IPs/hosts
// and supports disambiguating via `alias@host` or `alias@host:folder`.
func ResolveCLITarget(cfg AppConfig, cwd string, args []string) (CLIOpenTarget, error) {
	var target CLIOpenTarget
	if len(args) == 0 {
		return target, nil
	}

	rawLocal := strings.TrimSpace(args[0])
	if rawLocal != "" {
		resolved, err := resolveCLILocalPath(cwd, rawLocal)
		if err != nil {
			return target, err
		}
		target.LocalPath = resolved
	}

	if len(args) >= 2 {
		remoteSpec := strings.TrimSpace(args[1])
		if remoteSpec != "" {
			mid, fid, err := resolveCLIRemoteSpec(cfg.Machines, remoteSpec)
			if err != nil {
				return target, err
			}
			target.MachineID = mid
			target.FolderID = fid
		}
	}

	if len(args) > 2 {
		return target, fmt.Errorf("参数过多: %s", strings.Join(args[2:], " "))
	}

	return target, nil
}

func resolveCLILocalPath(cwd, raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", nil
	}
	// Preserve Windows UNC / WSL paths (e.g. \\wsl.localhost\Ubuntu\home\user).
	if strings.HasPrefix(p, `\\`) {
		return filepath.Clean(p), nil
	}
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		resolved, err := normalizeLocalPath(p)
		if err != nil {
			return "", err
		}
		p = resolved
	} else if !filepath.IsAbs(p) && !isWindowsDrivePath(p) {
		if cwd == "" {
			cwd, _ = os.Getwd()
		}
		p = filepath.Join(cwd, p)
	}
	p = filepath.Clean(p)
	if !isWindowsDrivePath(p) {
		if abs, err := filepath.Abs(p); err == nil {
			p = filepath.Clean(abs)
		}
	}
	info, err := os.Stat(p)
	if err != nil {
		return "", fmt.Errorf("本地路径不存在: %s", p)
	}
	if !info.IsDir() {
		p = filepath.Dir(p)
	}
	return p, nil
}

func isWindowsDrivePath(p string) bool {
	return len(p) >= 2 && ((p[0] >= 'A' && p[0] <= 'Z') || (p[0] >= 'a' && p[0] <= 'z')) && p[1] == ':'
}

func resolveCLIRemoteSpec(machines []Machine, spec string) (machineID, folderID string, err error) {
	machinePart := spec
	folderPart := ""
	hasFolder := false
	if idx := strings.IndexByte(spec, ':'); idx >= 0 {
		machinePart = strings.TrimSpace(spec[:idx])
		folderPart = strings.TrimSpace(spec[idx+1:])
		hasFolder = true
	}
	if machinePart == "" {
		return "", "", fmt.Errorf("无效的目标格式: %q", spec)
	}

	aliasFilter := machinePart
	hostFilter := ""
	if at := strings.LastIndexByte(machinePart, '@'); at > 0 && at < len(machinePart)-1 {
		aliasFilter = strings.TrimSpace(machinePart[:at])
		hostFilter = strings.TrimSpace(machinePart[at+1:])
	}

	var matches []Machine
	for _, m := range machines {
		if m.Alias != aliasFilter {
			continue
		}
		if hostFilter != "" && !strings.EqualFold(strings.TrimSpace(m.Host), hostFilter) {
			continue
		}
		matches = append(matches, m)
	}
	if len(matches) == 0 {
		if hostFilter != "" {
			return "", "", fmt.Errorf("未找到机器 %q (%s)", aliasFilter, hostFilter)
		}
		return "", "", fmt.Errorf("未找到名为 %q 的机器", aliasFilter)
	}
	if len(matches) > 1 {
		return "", "", &AmbiguousMachineError{
			Alias:      aliasFilter,
			FolderSpec: folderPart,
			HasFolder:  hasFolder,
			Matches:    matches,
		}
	}

	m := matches[0]
	fid, err := ResolveFolderForMachine(m, folderPart, hasFolder)
	if err != nil {
		return "", "", err
	}
	return m.ID, fid, nil
}

// --- Single-instance Local Loopback IPC ---

type ipcEndpoint struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
	PID   int    `json:"pid"`
}

// IPCServer listens on loopback so `gink` CLI invocations can control a running GUI instance.
type IPCServer struct {
	filePath string
	token    string
	ln       net.Listener
	srv      *http.Server
	once     sync.Once
}

func ipcFilePath(configDir string) string {
	return filepath.Join(configDir, "ipc.json")
}

// StartIPCServer starts a local loopback HTTP listener for single-instance CLI handoff.
func StartIPCServer(configDir string, onOpen func(CLIOpenTarget)) (*IPCServer, error) {
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	var tokBytes [16]byte
	_, _ = rand.Read(tokBytes[:])
	token := hex.EncodeToString(tokBytes[:])

	mux := http.NewServeMux()
	mux.HandleFunc("/open", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if r.Header.Get("X-Ginkgo-Token") != token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var target CLIOpenTarget
		if err := json.NewDecoder(r.Body).Decode(&target); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if onOpen != nil {
			onOpen(target)
		}
		w.WriteHeader(http.StatusOK)
	})

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 3 * time.Second,
	}

	port := ln.Addr().(*net.TCPAddr).Port
	ep := ipcEndpoint{
		Port:  port,
		Token: token,
		PID:   os.Getpid(),
	}
	raw, _ := json.Marshal(ep)
	fp := ipcFilePath(configDir)
	if err := os.WriteFile(fp, raw, 0o600); err != nil {
		_ = ln.Close()
		return nil, err
	}

	s := &IPCServer{
		filePath: fp,
		token:    token,
		ln:       ln,
		srv:      srv,
	}
	go func() { _ = srv.Serve(ln) }()
	return s, nil
}

// Close shuts down the IPC server and removes ipc.json if still owned by this instance.
func (s *IPCServer) Close() {
	if s == nil {
		return
	}
	s.once.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = s.srv.Shutdown(ctx)
		_ = s.ln.Close()
		if data, err := os.ReadFile(s.filePath); err == nil {
			var ep ipcEndpoint
			if json.Unmarshal(data, &ep) == nil && ep.Token == s.token {
				_ = os.Remove(s.filePath)
			}
		}
	})
}

// SendIPCOpen attempts to deliver target to an already-running Ginkgo instance.
// Returns (true, nil) if delivered, or (false, nil) if no live instance was found.
func SendIPCOpen(configDir string, target CLIOpenTarget) (bool, error) {
	data, err := os.ReadFile(ipcFilePath(configDir))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	var ep ipcEndpoint
	if err := json.Unmarshal(data, &ep); err != nil || ep.Port <= 0 || ep.Token == "" {
		return false, nil
	}
	body, err := json.Marshal(target)
	if err != nil {
		return false, err
	}
	url := fmt.Sprintf("http://127.0.0.1:%d/open", ep.Port)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Ginkgo-Token", ep.Token)

	client := &http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := client.Do(req)
	if err != nil {
		return false, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return true, nil
	}
	return false, nil
}
