package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"

	"ginkgo/internal/ftpapp"
)

func resolveCLIConfigDir() string {
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil && dir != "" {
		return dir
	}
	switch runtime.GOOS {
	case "darwin":
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return filepath.Join(home, "Library", "Application Support", "Ginkgo")
		}
	case "windows":
		if appData := os.Getenv("APPDATA"); appData != "" {
			return filepath.Join(appData, "Ginkgo")
		}
	default:
		if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
			return filepath.Join(xdg, "Ginkgo")
		}
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return filepath.Join(home, ".config", "Ginkgo")
		}
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".ginkgo")
}

// maybeRunCLI handles `gink` / `--cli` invocations before GUI initialization.
// Returns (true, exitCode) when the process ran in CLI mode and should exit immediately.
func maybeRunCLI(args []string) (bool, int) {
	if len(args) == 0 {
		return false, 0
	}

	isCLI := false
	var cliArgs []string
	base := strings.ToLower(strings.TrimSuffix(filepath.Base(args[0]), ".exe"))
	if base == "gink" {
		isCLI = true
		cliArgs = args[1:]
	} else if len(args) >= 2 && args[1] == "--cli" {
		isCLI = true
		cliArgs = args[2:]
	}
	if !isCLI {
		return false, 0
	}

	attachParentConsole()

	for _, a := range cliArgs {
		if a == "-h" || a == "--help" {
			fmt.Println("Usage:")
			fmt.Println("  gink <path>                  Open local directory")
			fmt.Println("  gink <path> <alias>          Open local directory and connect machine default folder")
			fmt.Println("  gink <path> <alias>:<folder> Open local directory and connect preset folder")
			return true, 0
		}
	}

	configDir := resolveCLIConfigDir()
	svc, err := ftpapp.NewService(ftpapp.ServiceOptions{ConfigDir: configDir})
	if err != nil {
		fmt.Fprintf(os.Stderr, "gink: %v\n", err)
		return true, 1
	}
	cfg := svc.GetConfig()
	svc.Close()

	cwd, _ := os.Getwd()
	target, err := ftpapp.ResolveCLITarget(cfg, cwd, cliArgs)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gink: %v\n", err)
		return true, 1
	}

	// If a GUI instance is already running, hand off via local IPC and exit immediately.
	if delivered, _ := ftpapp.SendIPCOpen(configDir, target); delivered {
		return true, 0
	}

	// Otherwise launch a detached GUI instance passing the resolved open target.
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "gink: %v\n", err)
		return true, 1
	}
	var guiArgs []string
	if target.LocalPath != "" {
		guiArgs = append(guiArgs, "--open-local", target.LocalPath)
	}
	if target.MachineID != "" {
		guiArgs = append(guiArgs, "--open-machine", target.MachineID)
	}
	if target.FolderID != "" {
		guiArgs = append(guiArgs, "--open-folder", target.FolderID)
	}
	cmd := exec.Command(exe, guiArgs...)
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "gink: 无法启动 Ginkgo: %v\n", err)
		return true, 1
	}
	_ = cmd.Process.Release()
	return true, 0
}

// parseInitialCLITarget extracts `--open-local`, `--open-machine`, `--open-folder` flags passed by CLI handoff.
func parseInitialCLITarget(args []string) ftpapp.CLIOpenTarget {
	var t ftpapp.CLIOpenTarget
	for i := 1; i+1 < len(args); i++ {
		switch args[i] {
		case "--open-local":
			t.LocalPath = args[i+1]
			i++
		case "--open-machine":
			t.MachineID = args[i+1]
			i++
		case "--open-folder":
			t.FolderID = args[i+1]
			i++
		}
	}
	return t
}
