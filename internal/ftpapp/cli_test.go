package ftpapp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestResolveCLITarget(t *testing.T) {
	dir := t.TempDir()
	cfg := AppConfig{
		Machines: []Machine{
			{
				ID:    "m1",
				Alias: "mini",
				Host:  "10.0.0.10",
				Folders: []PresetFolder{
					{ID: "f1", Name: "主目录", Path: "~"},
					{ID: "f2", Name: "部署", Path: "/srv/app"},
				},
			},
			{
				ID:    "m2",
				Alias: "dup",
				Host:  "10.0.0.1",
				Folders: []PresetFolder{
					{ID: "f3", Name: "主目录", Path: "~"},
				},
			},
			{
				ID:    "m3",
				Alias: "dup",
				Host:  "10.0.0.2",
				Folders: []PresetFolder{
					{ID: "f4", Name: "主目录", Path: "~"},
				},
			},
		},
	}

	// gink .
	got, err := ResolveCLITarget(cfg, dir, []string{"."})
	if err != nil {
		t.Fatalf("gink . failed: %v", err)
	}
	if got.LocalPath != dir || got.MachineID != "" || got.FolderID != "" {
		t.Fatalf("unexpected target for `gink .`: %+v", got)
	}

	// gink . mini -> default (first) preset folder
	got, err = ResolveCLITarget(cfg, dir, []string{".", "mini"})
	if err != nil {
		t.Fatalf("gink . mini failed: %v", err)
	}
	if got.MachineID != "m1" || got.FolderID != "f1" {
		t.Fatalf("unexpected target for `gink . mini`: %+v", got)
	}

	// gink . mini:~ -> matches path "~"
	got, err = ResolveCLITarget(cfg, dir, []string{".", "mini:~"})
	if err != nil {
		t.Fatalf("gink . mini:~ failed: %v", err)
	}
	if got.MachineID != "m1" || got.FolderID != "f1" {
		t.Fatalf("unexpected target for `gink . mini:~`: %+v", got)
	}

	// gink . mini:部署 -> matches folder display name
	got, err = ResolveCLITarget(cfg, dir, []string{".", "mini:部署"})
	if err != nil {
		t.Fatalf("gink . mini:部署 failed: %v", err)
	}
	if got.MachineID != "m1" || got.FolderID != "f2" {
		t.Fatalf("unexpected target for `gink . mini:部署`: %+v", got)
	}

	// Duplicate alias must fail and list both IPs.
	_, err = ResolveCLITarget(cfg, dir, []string{".", "dup"})
	if err == nil {
		t.Fatal("expected error for duplicate machine alias")
	}
	if !strings.Contains(err.Error(), "10.0.0.1") || !strings.Contains(err.Error(), "10.0.0.2") {
		t.Fatalf("expected duplicate alias error to list both IPs, got: %v", err)
	}

	// Disambiguate duplicate alias with @IP.
	got, err = ResolveCLITarget(cfg, dir, []string{".", "dup@10.0.0.2"})
	if err != nil || got.MachineID != "m3" || got.FolderID != "f4" {
		t.Fatalf("expected dup@10.0.0.2 to resolve to m3/f4, got %+v err=%v", got, err)
	}

	// Missing machine -> error.
	if _, err := ResolveCLITarget(cfg, dir, []string{".", "missing"}); err == nil {
		t.Fatal("expected error for unknown machine")
	}
	// Missing folder -> error.
	if _, err := ResolveCLITarget(cfg, dir, []string{".", "mini:nope"}); err == nil {
		t.Fatal("expected error for unknown preset folder")
	}
	// Missing local path -> error.
	if _, err := ResolveCLITarget(cfg, dir, []string{filepath.Join(dir, "does-not-exist")}); err == nil {
		t.Fatal("expected error for missing local path")
	}

	// Windows WSL UNC path preserved.
	got, err = ResolveCLITarget(cfg, dir, []string{`\\wsl.localhost\Ubuntu\home\alex`})
	if err != nil {
		t.Fatalf("expected UNC path to pass cleanly, got err=%v", err)
	}
	if !strings.HasPrefix(got.LocalPath, `\\wsl.localhost`) {
		t.Fatalf("expected UNC path preserved, got %q", got.LocalPath)
	}
}

func TestIPCRoundTrip(t *testing.T) {
	cfgDir := t.TempDir()
	gotCh := make(chan CLIOpenTarget, 1)

	srv, err := StartIPCServer(cfgDir, func(target CLIOpenTarget) {
		gotCh <- target
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	want := CLIOpenTarget{
		LocalPath: "/tmp/demo",
		MachineID: "m1",
		FolderID:  "f2",
	}
	ok, err := SendIPCOpen(cfgDir, want)
	if err != nil || !ok {
		t.Fatalf("expected SendIPCOpen to deliver, ok=%v err=%v", ok, err)
	}

	select {
	case got := <-gotCh:
		if got != want {
			t.Fatalf("IPC payload mismatch: got %+v want %+v", got, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for IPC open event")
	}

	srv.Close()
	if _, err := os.Stat(ipcFilePath(cfgDir)); !os.IsNotExist(err) {
		t.Fatalf("expected ipc.json removed after Close, err=%v", err)
	}
}

func TestWSLHelpers(t *testing.T) {
	// UTF-16LE with BOM, CRLF, and docker-desktop entries.
	raw := []byte{
		0xFF, 0xFE,
		'U', 0, 'b', 0, 'u', 0, 'n', 0, 't', 0, 'u', 0, '\r', 0, '\n', 0,
		'd', 0, 'o', 0, 'c', 0, 'k', 0, 'e', 0, 'r', 0, '-', 0, 'd', 0, 'e', 0, 's', 0, 'k', 0, 't', 0, 'o', 0, 'p', 0, '\r', 0, '\n', 0,
		'D', 0, 'e', 0, 'b', 0, 'i', 0, 'a', 0, 'n', 0, '\r', 0, '\n', 0,
		0, 0,
	}
	distros := parseWSLDistros(raw)
	if len(distros) != 2 || distros[0] != "Ubuntu" || distros[1] != "Debian" {
		t.Fatalf("unexpected parsed WSL distros: %#v", distros)
	}

	got, ok := windowsDriveToWSLPath(`\\?\C:\Users\Alex\Apps\Ginkgo.exe`, "/mnt")
	if !ok || got != "/mnt/c/Users/Alex/Apps/Ginkgo.exe" {
		t.Fatalf("unexpected windowsDriveToWSLPath result: %q ok=%v", got, ok)
	}
}
