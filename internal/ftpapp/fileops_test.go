package ftpapp

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestIsHiddenFileName(t *testing.T) {
	hidden := []string{
		".DS_Store",
		".env",
		".~lock.report.docx#",
		"~$report.docx",
		"~$budget.xlsx",
		"~WRL0001.tmp",
		"~ABCD.TMP",
		"notes.txt~",
		"Thumbs.db",
		"desktop.ini",
		"$RECYCLE.BIN",
	}
	for _, name := range hidden {
		if !IsHiddenFileName(name) {
			t.Errorf("expected %q to be treated as hidden", name)
		}
	}

	visible := []string{
		"report.docx",
		"budget.xlsx",
		"temp.tmp",
		"notes.md",
		"folder",
	}
	for _, name := range visible {
		if IsHiddenFileName(name) {
			t.Errorf("expected %q to be visible", name)
		}
	}
}

func TestLocalCopyAndMove(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(root, "hello.txt")
	if err := os.WriteFile(src, []byte("hello world"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Copy into same directory creates "hello copy.txt".
	if err := copyLocal([]string{src}, root); err != nil {
		t.Fatalf("same-dir copyLocal failed: %v", err)
	}
	copy1 := filepath.Join(root, "hello copy.txt")
	data, err := os.ReadFile(copy1)
	if err != nil || string(data) != "hello world" {
		t.Fatalf("expected hello copy.txt with matching content, err=%v data=%q", err, string(data))
	}

	// Move copy1 into subfolder sub.
	if err := moveLocal([]string{copy1}, sub); err != nil {
		t.Fatalf("moveLocal into subfolder failed: %v", err)
	}
	if _, err := os.Stat(copy1); !os.IsNotExist(err) {
		t.Fatalf("expected source removed after moveLocal, err=%v", err)
	}
	moved := filepath.Join(sub, "hello copy.txt")
	if data, err := os.ReadFile(moved); err != nil || string(data) != "hello world" {
		t.Fatalf("expected moved file in sub, err=%v data=%q", err, string(data))
	}

	// Moving a folder into itself must fail cleanly.
	if err := moveLocal([]string{sub}, sub); err == nil {
		t.Fatal("expected error moving folder into itself")
	}
}

func TestRemoteCopyAndMove(t *testing.T) {
	cfgDir := t.TempDir()
	remote := newMemRemoteClient("/home/dev")
	remote.dirs["/home/dev/sub"] = true
	remote.files["/home/dev/doc.txt"] = []byte("remote data")

	svc, err := NewService(ServiceOptions{
		ConfigDir: cfgDir,
		Dial: func(_ context.Context, _ Machine) (RemoteClient, error) {
			return remote.fork(), nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	m, err := svc.AddMachine(AddMachineRequest{
		Alias:      "dev",
		Protocol:   ProtocolSFTP,
		Host:       "10.0.0.9",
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

	docEntry := FileEntry{Name: "doc.txt", Path: "/home/dev/doc.txt"}
	// Same-dir remote copy creates "doc copy.txt".
	if err := svc.CopyRemote(context.Background(), sid, []FileEntry{docEntry}, "/home/dev"); err != nil {
		t.Fatalf("CopyRemote failed: %v", err)
	}
	if string(remote.files["/home/dev/doc copy.txt"]) != "remote data" {
		t.Fatalf("expected /home/dev/doc copy.txt created, files=%v", remote.files)
	}

	// Move copied file into /home/dev/sub.
	copyEntry := FileEntry{Name: "doc copy.txt", Path: "/home/dev/doc copy.txt"}
	if err := svc.MoveRemote(sid, []FileEntry{copyEntry}, "/home/dev/sub"); err != nil {
		t.Fatalf("MoveRemote failed: %v", err)
	}
	if _, exists := remote.files["/home/dev/doc copy.txt"]; exists {
		t.Fatal("expected old path removed after MoveRemote")
	}
	if string(remote.files["/home/dev/sub/doc copy.txt"]) != "remote data" {
		t.Fatal("expected moved file at /home/dev/sub/doc copy.txt")
	}
}
