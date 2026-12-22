package ftpapp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

type countingRemoteClient struct {
	*memRemoteClient
	downloads *atomic.Int32
}

func (c *countingRemoteClient) Download(ctx context.Context, remotePath string, dst io.Writer, onProgress func(int64)) (int64, error) {
	c.downloads.Add(1)
	return c.memRemoteClient.Download(ctx, remotePath, dst, onProgress)
}

func TestRemotePreviewCacheSizeLimitReuseAndCleanup(t *testing.T) {
	cfgDir := t.TempDir()
	dstDir := t.TempDir()
	remote := newMemRemoteClient("/home/dev")
	remote.files["/home/dev/notes.md"] = []byte("# Hello Ginkgo\n")
	remote.files["/home/dev/huge.bin"] = bytes.Repeat([]byte("A"), int(MaxPreviewFileSize)+128)
	var downloadCalls atomic.Int32
	doneCh := make(chan TransferTask, 4)

	svc, err := NewService(ServiceOptions{
		ConfigDir: cfgDir,
		Dial: func(_ context.Context, _ Machine) (RemoteClient, error) {
			return &countingRemoteClient{memRemoteClient: remote.fork(), downloads: &downloadCalls}, nil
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

	m, err := svc.AddMachine(AddMachineRequest{
		Alias:      "dev",
		Protocol:   ProtocolSFTP,
		Host:       "10.0.0.5",
		DefaultDir: "~",
		FolderName: "主目录",
	})
	if err != nil {
		t.Fatal(err)
	}
	sid := m.Folders[0].ID
	if _, err := svc.ConnectSession(context.Background(), m.ID, sid, "~"); err != nil {
		t.Fatal(err)
	}

	// 1. Files > 10 MB rejected immediately by reported size.
	_, err = svc.FetchRemoteForPreview(context.Background(), sid, FileEntry{
		Name: "huge.bin",
		Path: "/home/dev/huge.bin",
		Size: MaxPreviewFileSize + 1,
	})
	if !errors.Is(err, ErrPreviewTooLarge) {
		t.Fatalf("expected ErrPreviewTooLarge for >10MB file, got %v", err)
	}

	// 2. Files > 10 MB with unknown reported size (0) rejected mid-stream.
	_, err = svc.FetchRemoteForPreview(context.Background(), sid, FileEntry{
		Name: "huge.bin",
		Path: "/home/dev/huge.bin",
		Size: 0,
	})
	if !errors.Is(err, ErrPreviewTooLarge) {
		t.Fatalf("expected ErrPreviewTooLarge when streaming >10MB file, got %v", err)
	}
	downloadCalls.Store(0)

	// 3. Normal file cached into session temp dir with original filename preserved.
	entry := FileEntry{
		Name:    "notes.md",
		Path:    "/home/dev/notes.md",
		Size:    int64(len(remote.files["/home/dev/notes.md"])),
		ModTime: 0,
	}
	cached1, err := svc.FetchRemoteForPreview(context.Background(), sid, entry)
	if err != nil {
		t.Fatalf("FetchRemoteForPreview failed: %v", err)
	}
	if filepath.Base(cached1) != "notes.md" {
		t.Fatalf("expected filename notes.md preserved, got %q", cached1)
	}
	if got := downloadCalls.Load(); got != 1 {
		t.Fatalf("expected 1 remote download for initial preview, got %d", got)
	}

	// 4. Second preview fetch hits cache without hitting network.
	cached2, err := svc.FetchRemoteForPreview(context.Background(), sid, entry)
	if err != nil || cached2 != cached1 {
		t.Fatalf("expected cache hit returning %q, got %q err=%v", cached1, cached2, err)
	}
	if got := downloadCalls.Load(); got != 1 {
		t.Fatalf("expected 0 extra remote downloads on preview cache hit, got %d", got)
	}

	// 5. Subsequent StartDownload for the same remote file copies directly from preview cache (0 extra remote downloads).
	if _, err := svc.StartDownload(sid, []string{"/home/dev/notes.md"}, dstDir); err != nil {
		t.Fatalf("StartDownload failed: %v", err)
	}
	select {
	case finished := <-doneCh:
		if finished.Status != TransferCompleted {
			t.Fatalf("download from preview cache failed: %+v", finished)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for download")
	}
	if got := downloadCalls.Load(); got != 1 {
		t.Fatalf("expected StartDownload to reuse preview cache with 0 extra network downloads, got %d total", got)
	}
	copied, err := os.ReadFile(filepath.Join(dstDir, "notes.md"))
	if err != nil || string(copied) != "# Hello Ginkgo\n" {
		t.Fatalf("downloaded file mismatch: %q err=%v", string(copied), err)
	}

	// 6. Closing service deletes the session temp directory and cached file.
	cacheRoot := filepath.Dir(filepath.Dir(cached1))
	svc.Close()
	if _, err := os.Stat(cached1); !os.IsNotExist(err) {
		t.Fatalf("expected cached preview file deleted on Close, err=%v", err)
	}
	if _, err := os.Stat(cacheRoot); !os.IsNotExist(err) {
		t.Fatalf("expected preview cache root deleted on Close, err=%v", err)
	}
}
