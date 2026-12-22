package ftpapp

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRemotePreviewCacheSizeLimitAndCleanup(t *testing.T) {
	cfgDir := t.TempDir()
	remote := newMemRemoteClient("/home/dev")
	remote.files["/home/dev/notes.md"] = []byte("# Hello Ginkgo\n")
	remote.files["/home/dev/huge.bin"] = bytes.Repeat([]byte("A"), int(MaxPreviewFileSize)+128)

	svc, err := NewService(ServiceOptions{
		ConfigDir: cfgDir,
		Dial: func(_ context.Context, _ Machine) (RemoteClient, error) {
			return remote.fork(), nil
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

	// 3. Normal file cached into session temp dir with original filename preserved.
	entry := FileEntry{
		Name:    "notes.md",
		Path:    "/home/dev/notes.md",
		Size:    int64(len(remote.files["/home/dev/notes.md"])),
		ModTime: 1700000000000,
	}
	cached1, err := svc.FetchRemoteForPreview(context.Background(), sid, entry)
	if err != nil {
		t.Fatalf("FetchRemoteForPreview failed: %v", err)
	}
	if filepath.Base(cached1) != "notes.md" {
		t.Fatalf("expected filename notes.md preserved, got %q", cached1)
	}
	data, err := os.ReadFile(cached1)
	if err != nil || string(data) != "# Hello Ginkgo\n" {
		t.Fatalf("unexpected cached file contents: %q err=%v", string(data), err)
	}

	// 4. Second fetch hits cache and returns identical cached path.
	cached2, err := svc.FetchRemoteForPreview(context.Background(), sid, entry)
	if err != nil || cached2 != cached1 {
		t.Fatalf("expected cache hit returning %q, got %q err=%v", cached1, cached2, err)
	}

	// 5. Closing service deletes the session temp directory and cached file.
	cacheRoot := filepath.Dir(filepath.Dir(cached1))
	svc.Close()
	if _, err := os.Stat(cached1); !os.IsNotExist(err) {
		t.Fatalf("expected cached preview file deleted on Close, err=%v", err)
	}
	if _, err := os.Stat(cacheRoot); !os.IsNotExist(err) {
		t.Fatalf("expected preview cache root deleted on Close, err=%v", err)
	}
}
