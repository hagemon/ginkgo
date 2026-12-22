package ftpapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// MaxPreviewFileSize is the maximum remote file size allowed for direct preview (10 MB).
const MaxPreviewFileSize int64 = 10 * 1024 * 1024

// ErrPreviewTooLarge is returned when a remote file exceeds MaxPreviewFileSize.
var ErrPreviewTooLarge = errors.New("文件大于 10 MB，暂不支持直接预览")

type previewCacheEntry struct {
	localPath string
	size      int64
	modTime   int64
}

type limitedWriter struct {
	w       io.Writer
	limit   int64
	written int64
}

func (lw *limitedWriter) Write(p []byte) (int, error) {
	if lw.written+int64(len(p)) > lw.limit {
		return 0, ErrPreviewTooLarge
	}
	n, err := lw.w.Write(p)
	lw.written += int64(n)
	return n, err
}

func sanitizePreviewFileName(name string) string {
	base := filepath.Base(strings.ReplaceAll(strings.TrimSpace(name), "\\", "/"))
	if base == "" || base == "." || base == ".." || base == "/" {
		return "preview.bin"
	}
	return base
}

func previewCacheKey(machineID, remotePath string) string {
	clean := path.Clean(strings.ReplaceAll(strings.TrimSpace(remotePath), "\\", "/"))
	return fmt.Sprintf("%s|%s", machineID, clean)
}

func (s *Service) ensurePreviewDir() (string, error) {
	s.previewMu.Lock()
	defer s.previewMu.Unlock()
	if s.previewDir != "" {
		if st, err := os.Stat(s.previewDir); err == nil && st.IsDir() {
			return s.previewDir, nil
		}
	}
	dir, err := os.MkdirTemp("", "ginkgo-preview-*")
	if err != nil {
		return "", err
	}
	s.previewDir = dir
	if s.previewCache == nil {
		s.previewCache = make(map[string]previewCacheEntry)
	}
	return dir, nil
}

func (s *Service) cleanupPreviewCache() {
	s.previewMu.Lock()
	dir := s.previewDir
	s.previewDir = ""
	s.previewCache = nil
	s.previewMu.Unlock()
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
}

// lookupPreviewCache returns an existing cached local file path when a previously
// previewed remote file matches the same machine, path, size, and modTime.
func (s *Service) lookupPreviewCache(machineID, remotePath string, size, modTime int64) (string, bool) {
	key := previewCacheKey(machineID, remotePath)
	s.previewMu.Lock()
	cached, ok := s.previewCache[key]
	s.previewMu.Unlock()
	if !ok || cached.localPath == "" {
		return "", false
	}
	if size > 0 && cached.size != size {
		return "", false
	}
	if modTime > 0 && cached.modTime > 0 && cached.modTime != modTime {
		return "", false
	}
	st, err := os.Stat(cached.localPath)
	if err != nil || st.IsDir() {
		return "", false
	}
	if size > 0 && st.Size() != size {
		return "", false
	}
	return cached.localPath, true
}

// FetchRemoteForPreview downloads a remote file (<= 10 MB) into Ginkgo's session
// temp directory so it can be opened with macOS Quick Look or the OS default app.
// Cached files persist until Service.Close() is called when Ginkgo exits, and can
// also be reused directly when downloading the same file.
func (s *Service) FetchRemoteForPreview(ctx context.Context, sessionID string, entry FileEntry) (string, error) {
	if entry.IsDir {
		return "", errors.New("无法预览文件夹")
	}
	if entry.Size > MaxPreviewFileSize {
		return "", ErrPreviewTooLarge
	}
	sess := s.getSession(sessionID)
	if sess == nil || sess.client == nil || sess.state.Status != StatusConnected {
		return "", errors.New("远端机器尚未连接")
	}

	machineID := sess.state.MachineID
	resolvedPath := sess.client.ResolvePath(entry.Path)
	if cachedPath, ok := s.lookupPreviewCache(machineID, resolvedPath, entry.Size, entry.ModTime); ok {
		return cachedPath, nil
	}

	rootDir, err := s.ensurePreviewDir()
	if err != nil {
		return "", err
	}
	slotDir, err := os.MkdirTemp(rootDir, "f-*")
	if err != nil {
		return "", err
	}
	fileName := sanitizePreviewFileName(entry.Name)
	targetPath := filepath.Join(slotDir, fileName)
	partPath := targetPath + ".part"

	f, err := os.Create(partPath)
	if err != nil {
		_ = os.RemoveAll(slotDir)
		return "", err
	}

	lw := &limitedWriter{w: f, limit: MaxPreviewFileSize}
	written, dlErr := sess.client.Download(ctx, resolvedPath, lw, nil)
	closeErr := f.Close()
	if dlErr != nil {
		_ = os.RemoveAll(slotDir)
		if errors.Is(dlErr, ErrPreviewTooLarge) {
			return "", ErrPreviewTooLarge
		}
		return "", dlErr
	}
	if closeErr != nil {
		_ = os.RemoveAll(slotDir)
		return "", closeErr
	}
	if err := os.Rename(partPath, targetPath); err != nil {
		_ = os.RemoveAll(slotDir)
		return "", err
	}

	actualSize := written
	if actualSize <= 0 {
		if st, err := os.Stat(targetPath); err == nil {
			actualSize = st.Size()
		}
	}

	key := previewCacheKey(machineID, resolvedPath)
	s.previewMu.Lock()
	if s.previewCache != nil {
		s.previewCache[key] = previewCacheEntry{
			localPath: targetPath,
			size:      actualSize,
			modTime:   entry.ModTime,
		}
	}
	s.previewMu.Unlock()
	return targetPath, nil
}
