package ftpapp

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jlaffaye/ftp"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// RemoteClient abstracts FTP, FTPS, and SFTP operations behind a unified interface.
type RemoteClient interface {
	HomeDir() string
	ResolvePath(raw string) string
	List(raw string) (ListResult, error)
	Stat(raw string) (FileEntry, error)
	MkdirAll(raw string) error
	Rename(oldPath, newPath string) error
	Delete(targetPath string, isDir bool) error
	Download(ctx context.Context, remotePath string, dst io.Writer, onProgress func(written int64)) (int64, error)
	Upload(ctx context.Context, remotePath string, src io.Reader) error
	Ping() error
	Close() error
}

func dialRemote(ctx context.Context, m Machine) (RemoteClient, error) {
	switch normalizeProtocol(m.Protocol) {
	case ProtocolSFTP:
		return dialSFTP(ctx, m)
	case ProtocolFTPS:
		return dialFTP(ctx, m, true)
	default:
		return dialFTP(ctx, m, false)
	}
}

func resolveRemotePath(raw, homeDir string) string {
	home := strings.TrimSpace(homeDir)
	if home == "" {
		home = "/"
	}
	home = path.Clean(strings.ReplaceAll(home, "\\", "/"))
	if !strings.HasPrefix(home, "/") {
		home = "/" + home
	}

	p := strings.TrimSpace(raw)
	if p == "" || p == "~" {
		return home
	}
	p = strings.ReplaceAll(p, "\\", "/")
	if strings.HasPrefix(p, "~/") {
		return path.Clean(path.Join(home, strings.TrimPrefix(p, "~/")))
	}
	if !strings.HasPrefix(p, "/") {
		return path.Clean(path.Join(home, p))
	}
	return path.Clean(p)
}

func remoteParent(p string) string {
	p = path.Clean(p)
	if p == "/" || p == "." || p == "" {
		return ""
	}
	parent := path.Dir(p)
	if parent == p {
		return ""
	}
	return parent
}

// --- FTP / FTPS client ---

type ftpClient struct {
	machine Machine
	useTLS  bool
	homeDir string

	mu           sync.Mutex
	conn         *ftp.ServerConn
	activeShared atomic.Int32
}

func openFTPConn(ctx context.Context, m Machine, useTLS bool) (*ftp.ServerConn, error) {
	return openFTPConnWithDial(ctx, m, useTLS, nil)
}

func openFTPConnWithDial(ctx context.Context, m Machine, useTLS bool, dialFn func(network, address string) (net.Conn, error)) (*ftp.ServerConn, error) {
	port := m.Port
	if port <= 0 {
		port = 21
	}
	addr := net.JoinHostPort(m.Host, fmt.Sprintf("%d", port))
	opts := []ftp.DialOption{
		ftp.DialWithContext(ctx),
		ftp.DialWithTimeout(12 * time.Second),
	}
	if dialFn != nil {
		opts = append(opts, ftp.DialWithDialFunc(dialFn))
	}
	if useTLS {
		opts = append(opts, ftp.DialWithExplicitTLS(&tls.Config{
			ServerName:         m.Host,
			InsecureSkipVerify: true,
		}))
	}
	conn, err := ftp.Dial(addr, opts...)
	if err != nil {
		return nil, fmt.Errorf("连接 %s 失败: %w", addr, err)
	}
	user := m.Username
	pass := m.Password
	if user == "" {
		user = "anonymous"
		if pass == "" {
			pass = "ginkgo@local"
		}
	}
	if err := conn.Login(user, pass); err != nil {
		_ = conn.Quit()
		return nil, fmt.Errorf("登录失败: %w", err)
	}
	return conn, nil
}

// openFTPConnTracked opens a dedicated FTP connection whose underlying control
// and data sockets can be forcefully closed immediately when a transfer is canceled.
func openFTPConnTracked(ctx context.Context, m Machine, useTLS bool) (*ftp.ServerConn, func(), error) {
	var mu sync.Mutex
	var conns []net.Conn
	var aborted bool
	abortAll := func() {
		mu.Lock()
		aborted = true
		list := conns
		conns = nil
		mu.Unlock()
		for _, nc := range list {
			_ = nc.Close()
		}
	}
	dialFn := func(network, address string) (net.Conn, error) {
		d := &net.Dialer{Timeout: 12 * time.Second}
		nc, err := d.DialContext(ctx, network, address)
		if err != nil {
			return nil, err
		}
		mu.Lock()
		if aborted {
			mu.Unlock()
			_ = nc.Close()
			return nil, context.Canceled
		}
		conns = append(conns, nc)
		mu.Unlock()
		return nc, nil
	}
	conn, err := openFTPConnWithDial(ctx, m, useTLS, dialFn)
	if err != nil {
		abortAll()
		return nil, nil, err
	}
	return conn, abortAll, nil
}

func dialFTP(ctx context.Context, m Machine, useTLS bool) (*ftpClient, error) {
	conn, err := openFTPConn(ctx, m, useTLS)
	if err != nil {
		return nil, err
	}
	home, err := conn.CurrentDir()
	if err != nil || strings.TrimSpace(home) == "" {
		home = "/"
	}
	home = resolveRemotePath(home, "/")
	return &ftpClient{
		machine: m,
		useTLS:  useTLS,
		homeDir: home,
		conn:    conn,
	}, nil
}

func (c *ftpClient) HomeDir() string {
	return c.homeDir
}

func (c *ftpClient) ResolvePath(raw string) string {
	return resolveRemotePath(raw, c.homeDir)
}

func (c *ftpClient) List(raw string) (ListResult, error) {
	resolved := c.ResolvePath(raw)

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.conn == nil {
		return ListResult{}, errors.New("连接已断开")
	}

	rawEntries, err := c.conn.List(resolved)
	if err != nil {
		// Some FTP servers prefer ChangeDir + List("") over List(path).
		if cdErr := c.conn.ChangeDir(resolved); cdErr != nil {
			return ListResult{}, fmt.Errorf("无法进入目录 %s: %w", resolved, err)
		}
		rawEntries, err = c.conn.List("")
		if err != nil {
			return ListResult{}, fmt.Errorf("读取目录 %s 失败: %w", resolved, err)
		}
	} else if len(rawEntries) == 1 && rawEntries[0] != nil && rawEntries[0].Type != ftp.EntryTypeFolder {
		// Many FTP servers return a 1-line listing for LIST <file> instead of an error.
		// Verify whether resolved is actually a directory via ChangeDir.
		name := rawEntries[0].Name
		if name == resolved || name == path.Base(resolved) {
			if cdErr := c.conn.ChangeDir(resolved); cdErr != nil {
				return ListResult{}, fmt.Errorf("%s 不是目录", resolved)
			}
		}
	}

	entries := make([]FileEntry, 0, len(rawEntries))
	for _, e := range rawEntries {
		if e == nil || e.Name == "" || e.Name == "." || e.Name == ".." {
			continue
		}
		isDir := e.Type == ftp.EntryTypeFolder
		var modTime int64
		if !e.Time.IsZero() {
			modTime = e.Time.UnixMilli()
		}
		entries = append(entries, FileEntry{
			Name:    e.Name,
			Path:    path.Join(resolved, e.Name),
			IsDir:   isDir,
			Size:    int64(e.Size),
			ModTime: modTime,
			Mode:    ftpEntryMode(e.Type),
		})
	}
	sortFileEntries(entries)

	return ListResult{
		Path:    resolved,
		Parent:  remoteParent(resolved),
		Entries: entries,
	}, nil
}

func ftpEntryMode(t ftp.EntryType) string {
	switch t {
	case ftp.EntryTypeFolder:
		return "drwxr-xr-x"
	case ftp.EntryTypeLink:
		return "lrwxrwxrwx"
	default:
		return "-rw-r--r--"
	}
}

func (c *ftpClient) Stat(raw string) (FileEntry, error) {
	resolved := c.ResolvePath(raw)
	if resolved == "/" {
		return FileEntry{Name: "/", Path: "/", IsDir: true}, nil
	}
	parent := path.Dir(resolved)
	base := path.Base(resolved)
	listing, err := c.List(parent)
	if err == nil {
		for _, e := range listing.Entries {
			if e.Name == base {
				return e, nil
			}
		}
	}
	// Fallback: try FileSize directly.
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return FileEntry{}, errors.New("连接已断开")
	}
	if size, sizeErr := c.conn.FileSize(resolved); sizeErr == nil {
		return FileEntry{Name: base, Path: resolved, IsDir: false, Size: size}, nil
	}
	return FileEntry{}, fmt.Errorf("未找到远端路径: %s", resolved)
}

func (c *ftpClient) MkdirAll(raw string) error {
	resolved := c.ResolvePath(raw)
	if resolved == "/" {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return errors.New("连接已断开")
	}
	return ftpMkdirAll(c.conn, resolved)
}

func (c *ftpClient) Rename(oldPath, newPath string) error {
	from := c.ResolvePath(oldPath)
	to := c.ResolvePath(newPath)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return errors.New("连接已断开")
	}
	return c.conn.Rename(from, to)
}

func (c *ftpClient) Delete(targetPath string, isDir bool) error {
	resolved := c.ResolvePath(targetPath)
	if resolved == "/" {
		return errors.New("不能删除根目录")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return errors.New("连接已断开")
	}
	if isDir {
		if err := c.conn.RemoveDirRecur(resolved); err != nil {
			return c.conn.RemoveDir(resolved)
		}
		return nil
	}
	return c.conn.Delete(resolved)
}

func ftpMkdirAll(conn *ftp.ServerConn, resolved string) error {
	parts := strings.Split(strings.TrimPrefix(resolved, "/"), "/")
	cur := ""
	for _, part := range parts {
		if part == "" {
			continue
		}
		cur += "/" + part
		_ = conn.MakeDir(cur)
	}
	return nil
}

func (c *ftpClient) Download(ctx context.Context, remotePath string, dst io.Writer, onProgress func(written int64)) (int64, error) {
	resolved := c.ResolvePath(remotePath)

	// Open a dedicated connection so transfers never block directory browsing.
	conn, abortAll, err := openFTPConnTracked(ctx, c.machine, c.useTLS)
	useShared := false
	if err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		// Fall back to shared connection if server enforces single-session limit.
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.conn == nil {
			return 0, err
		}
		conn = c.conn
		useShared = true
		c.activeShared.Add(1)
		defer c.activeShared.Add(-1)
	} else {
		defer func() {
			if ctx.Err() == nil {
				_ = conn.Quit()
			}
			abortAll()
		}()
	}

	resp, err := conn.Retr(resolved)
	if err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		return 0, fmt.Errorf("下载 %s 失败: %w", resolved, err)
	}
	defer resp.Close()

	// Abort both data and control sockets immediately if ctx is canceled.
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			if !useShared {
				abortAll()
			} else {
				_ = resp.Close()
			}
		case <-done:
		}
	}()

	return copyWithProgress(ctx, dst, resp, onProgress)
}

func (c *ftpClient) Upload(ctx context.Context, remotePath string, src io.Reader) error {
	resolved := c.ResolvePath(remotePath)

	conn, abortAll, err := openFTPConnTracked(ctx, c.machine, c.useTLS)
	useShared := false
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.conn == nil {
			return err
		}
		conn = c.conn
		useShared = true
		c.activeShared.Add(1)
		defer c.activeShared.Add(-1)
	} else {
		defer func() {
			if ctx.Err() == nil {
				_ = conn.Quit()
			}
			abortAll()
		}()
	}

	if dir := path.Dir(resolved); dir != "/" && dir != "." {
		_ = ftpMkdirAll(conn, dir)
	}

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			if !useShared {
				abortAll()
			}
		case <-done:
		}
	}()

	if err := conn.Stor(resolved, src); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("上传到 %s 失败: %w", resolved, err)
	}
	return nil
}

func (c *ftpClient) Ping() error {
	if c.activeShared.Load() > 0 {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return errors.New("连接已断开")
	}
	return c.conn.NoOp()
}

func (c *ftpClient) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return nil
	}
	err := c.conn.Quit()
	c.conn = nil
	return err
}

// --- SFTP client ---

type sftpClient struct {
	sshConn   *ssh.Client
	client    *sftp.Client
	homeDir   string
	closeOnce sync.Once
	closeErr  error
}

func dialSFTP(ctx context.Context, m Machine) (*sftpClient, error) {
	port := m.Port
	if port <= 0 {
		port = 22
	}
	addr := net.JoinHostPort(m.Host, fmt.Sprintf("%d", port))

	var auths []ssh.AuthMethod
	if m.PrivateKey != "" {
		if signer, err := loadPrivateKey(m.PrivateKey, m.Password); err == nil {
			auths = append(auths, ssh.PublicKeys(signer))
		} else {
			return nil, fmt.Errorf("读取私钥失败: %w", err)
		}
	}
	if m.Password != "" {
		auths = append(auths, ssh.Password(m.Password))
		auths = append(auths, ssh.KeyboardInteractive(func(_, _ string, questions []string, _ []bool) ([]string, error) {
			answers := make([]string, len(questions))
			for i := range questions {
				answers[i] = m.Password
			}
			return answers, nil
		}))
	}
	if len(auths) == 0 {
		// Try standard user SSH keys automatically when password/key is omitted.
		if home, err := os.UserHomeDir(); err == nil {
			for _, candidate := range []string{"id_ed25519", "id_rsa"} {
				p := filepath.Join(home, ".ssh", candidate)
				if signer, err := loadPrivateKey(p, ""); err == nil {
					auths = append(auths, ssh.PublicKeys(signer))
				}
			}
		}
	}

	user := m.Username
	if user == "" {
		user = "root"
	}

	cfg := &ssh.ClientConfig{
		User:            user,
		Auth:            auths,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         12 * time.Second,
	}

	dialer := &net.Dialer{Timeout: 12 * time.Second}
	rawConn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("连接 %s 失败: %w", addr, err)
	}
	sshClientConn, chans, reqs, err := ssh.NewClientConn(rawConn, addr, cfg)
	if err != nil {
		_ = rawConn.Close()
		return nil, fmt.Errorf("SSH 认证失败: %w", err)
	}
	sshConn := ssh.NewClient(sshClientConn, chans, reqs)

	sc, err := sftp.NewClient(sshConn)
	if err != nil {
		_ = sshConn.Close()
		return nil, fmt.Errorf("启动 SFTP 子系统失败: %w", err)
	}

	home, err := sc.Getwd()
	if err != nil || strings.TrimSpace(home) == "" {
		home = "/"
	}
	home = resolveRemotePath(home, "/")

	return &sftpClient{
		sshConn: sshConn,
		client:  sc,
		homeDir: home,
	}, nil
}

func loadPrivateKey(rawPath, passphrase string) (ssh.Signer, error) {
	resolved, err := normalizeLocalPath(rawPath)
	if err != nil {
		return nil, err
	}
	keyBytes, err := os.ReadFile(resolved)
	if err != nil {
		return nil, err
	}
	if passphrase != "" {
		if signer, err := ssh.ParsePrivateKeyWithPassphrase(keyBytes, []byte(passphrase)); err == nil {
			return signer, nil
		}
	}
	return ssh.ParsePrivateKey(keyBytes)
}

func (c *sftpClient) HomeDir() string {
	return c.homeDir
}

func (c *sftpClient) ResolvePath(raw string) string {
	return resolveRemotePath(raw, c.homeDir)
}

func (c *sftpClient) List(raw string) (ListResult, error) {
	resolved := c.ResolvePath(raw)
	infos, err := c.client.ReadDir(resolved)
	if err != nil {
		return ListResult{}, fmt.Errorf("读取目录 %s 失败: %w", resolved, err)
	}
	entries := make([]FileEntry, 0, len(infos))
	for _, info := range infos {
		name := info.Name()
		if name == "." || name == ".." {
			continue
		}
		fullPath := path.Join(resolved, name)
		isDir := info.IsDir()
		size := info.Size()
		if info.Mode()&os.ModeSymlink != 0 {
			if target, err := c.client.Stat(fullPath); err == nil {
				isDir = target.IsDir()
				size = target.Size()
			}
		}
		entries = append(entries, FileEntry{
			Name:    name,
			Path:    fullPath,
			IsDir:   isDir,
			Size:    size,
			ModTime: info.ModTime().UnixMilli(),
			Mode:    info.Mode().String(),
		})
	}
	sortFileEntries(entries)
	return ListResult{
		Path:    resolved,
		Parent:  remoteParent(resolved),
		Entries: entries,
	}, nil
}

func (c *sftpClient) Stat(raw string) (FileEntry, error) {
	resolved := c.ResolvePath(raw)
	info, err := c.client.Stat(resolved)
	if err != nil {
		return FileEntry{}, err
	}
	return FileEntry{
		Name:    info.Name(),
		Path:    resolved,
		IsDir:   info.IsDir(),
		Size:    info.Size(),
		ModTime: info.ModTime().UnixMilli(),
		Mode:    info.Mode().String(),
	}, nil
}

func (c *sftpClient) MkdirAll(raw string) error {
	return c.client.MkdirAll(c.ResolvePath(raw))
}

func (c *sftpClient) Rename(oldPath, newPath string) error {
	return c.client.Rename(c.ResolvePath(oldPath), c.ResolvePath(newPath))
}

func (c *sftpClient) Delete(targetPath string, isDir bool) error {
	resolved := c.ResolvePath(targetPath)
	if resolved == "/" {
		return errors.New("不能删除根目录")
	}
	if !isDir {
		return c.client.Remove(resolved)
	}
	return c.removeDirRecur(resolved)
}

func (c *sftpClient) removeDirRecur(dir string) error {
	infos, err := c.client.ReadDir(dir)
	if err != nil {
		return c.client.RemoveDirectory(dir)
	}
	for _, info := range infos {
		name := info.Name()
		if name == "." || name == ".." {
			continue
		}
		child := path.Join(dir, name)
		if info.IsDir() {
			if err := c.removeDirRecur(child); err != nil {
				return err
			}
		} else {
			if err := c.client.Remove(child); err != nil {
				return err
			}
		}
	}
	return c.client.RemoveDirectory(dir)
}

func (c *sftpClient) Download(ctx context.Context, remotePath string, dst io.Writer, onProgress func(written int64)) (int64, error) {
	resolved := c.ResolvePath(remotePath)
	src, err := c.client.Open(resolved)
	if err != nil {
		return 0, fmt.Errorf("打开远端文件 %s 失败: %w", resolved, err)
	}
	defer src.Close()

	// Close the SFTP file handle immediately on cancel so an in-flight Read unblocks.
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = src.Close()
		case <-done:
		}
	}()

	return copyWithProgress(ctx, dst, src, onProgress)
}

func (c *sftpClient) Upload(ctx context.Context, remotePath string, src io.Reader) error {
	resolved := c.ResolvePath(remotePath)
	if dir := path.Dir(resolved); dir != "/" && dir != "." {
		if err := c.client.MkdirAll(dir); err != nil {
			return err
		}
	}
	dst, err := c.client.Create(resolved)
	if err != nil {
		return fmt.Errorf("创建远端文件 %s 失败: %w", resolved, err)
	}

	// Close the SFTP file handle immediately on cancel so an in-flight Write unblocks.
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = dst.Close()
		case <-done:
		}
	}()

	_, copyErr := copyWithProgress(ctx, dst, src, nil)
	close(done)
	closeErr := dst.Close()
	if copyErr != nil {
		if ctx.Err() != nil {
			_ = c.client.Remove(resolved)
			return ctx.Err()
		}
		return copyErr
	}
	if ctx.Err() != nil {
		_ = c.client.Remove(resolved)
		return ctx.Err()
	}
	return closeErr
}

func (c *sftpClient) Ping() error {
	_, err := c.client.Getwd()
	return err
}

func (c *sftpClient) Close() error {
	c.closeOnce.Do(func() {
		err1 := c.client.Close()
		err2 := c.sshConn.Close()
		if err1 != nil {
			c.closeErr = err1
		} else {
			c.closeErr = err2
		}
	})
	return c.closeErr
}

func copyWithProgress(ctx context.Context, dst io.Writer, src io.Reader, onProgress func(written int64)) (int64, error) {
	buf := make([]byte, 64*1024)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		nr, rerr := src.Read(buf)
		if nr > 0 {
			nw, werr := dst.Write(buf[:nr])
			if nw > 0 {
				total += int64(nw)
				if onProgress != nil {
					onProgress(total)
				}
			}
			if werr != nil {
				return total, werr
			}
			if nr != nw {
				return total, io.ErrShortWrite
			}
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				return total, nil
			}
			return total, rerr
		}
	}
}
