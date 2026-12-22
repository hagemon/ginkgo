package ftpapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// MaxPreviewFileSize is the maximum remote file size allowed for direct preview (10 MB).
const MaxPreviewFileSize int64 = 10 * 1024 * 1024

// ErrPreviewTooLarge is returned when a remote file exceeds MaxPreviewFileSize.
var ErrPreviewTooLarge = errors.New("文件大于 10 MB，暂不支持直接预览")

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
		s.previewCache = make(map[string]string)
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

// FetchRemoteForPreview downloads a remote file (<= 10 MB) into Ginkgo's session
// temp directory so it can be opened with macOS Quick Look or the OS default app.
// Cached files persist until Service.Close() is called when Ginkgo exits.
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

	cacheKey := fmt.Sprintf("%s|%s|%d|%d", sessionID, entry.Path, entry.Size, entry.ModTime)
	s.previewMu.Lock()
	if cached, ok := s.previewCache[cacheKey]; ok && cached != "" {
		if st, err := os.Stat(cached); err == nil && !st.IsDir() {
			s.previewMu.Unlock()
			return cached, nil
		}
	}
	s.previewMu.Unlock()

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
	_, dlErr := sess.client.Download(ctx, entry.Path, lw, nil)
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

	s.previewMu.Lock()
	if s.previewCache != nil {
		s.previewCache[cacheKey] = targetPath
	}
	s.previewMu.Unlock()
	return targetPath, nil
}
