package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"golang.org/x/term"

	"ginkgo/internal/ftpapp"
	"ginkgo/internal/platform"
)

func resolveConfigDir() string {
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

// MaybeRun handles `gink` / `--cli` invocations before GUI initialization.
// Returns (true, exitCode) when the process ran in CLI mode and should exit immediately.
func MaybeRun(args []string) (bool, int) {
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

	platform.AttachParentConsole()

	for _, a := range cliArgs {
		if a == "-h" || a == "--help" {
			fmt.Println("Usage:")
			fmt.Println("  gink <path>                  Open local directory")
			fmt.Println("  gink <path> <alias>          Open local directory and connect machine default folder")
			fmt.Println("  gink <path> <alias>:<folder> Open local directory and connect preset folder")
			return true, 0
		}
	}

	configDir := resolveConfigDir()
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
		var amb *ftpapp.AmbiguousMachineError
		if errors.As(err, &amb) && term.IsTerminal(int(os.Stdin.Fd())) {
			chosen, pickErr := pickMachineInteractive(amb.Alias, amb.Matches)
			if pickErr != nil {
				if !errors.Is(pickErr, errCLICanceled) {
					fmt.Fprintf(os.Stderr, "gink: %v\n", pickErr)
				}
				return true, 1
			}
			fid, foldErr := ftpapp.ResolveFolderForMachine(chosen, amb.FolderSpec, amb.HasFolder)
			if foldErr != nil {
				fmt.Fprintf(os.Stderr, "gink: %v\n", foldErr)
				return true, 1
			}
			target.MachineID = chosen.ID
			target.FolderID = fid
		} else {
			fmt.Fprintf(os.Stderr, "gink: %v\n", err)
			return true, 1
		}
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

var errCLICanceled = errors.New("canceled")

// pickMachineInteractive lets the user choose among duplicate-alias machines using ↑/↓ and Enter.
func pickMachineInteractive(alias string, matches []ftpapp.Machine) (ftpapp.Machine, error) {
	fd := int(os.Stdin.Fd())
	oldState, err := term.MakeRaw(fd)
	if err != nil {
		return ftpapp.Machine{}, err
	}
	defer func() { _ = term.Restore(fd, oldState) }()

	out := os.Stderr
	selected := 0
	totalLines := len(matches) + 1

	render := func(redraw bool) {
		if redraw {
			fmt.Fprintf(out, "\x1b[%dA", totalLines)
		}
		fmt.Fprintf(out, "\r\x1b[2K找到多台名为 %q 的机器（↑/↓ 选择，Enter 确认，Esc 取消）：\r\n", alias)
		for i, m := range matches {
			if i == selected {
				fmt.Fprintf(out, "\r\x1b[2K  \x1b[36m❯\x1b[0m \x1b[1m%s\x1b[0m  \x1b[36m%s:%d\x1b[0m (%s)\r\n", m.Alias, m.Host, m.Port, m.Protocol)
			} else {
				fmt.Fprintf(out, "\r\x1b[2K    %s  %s:%d (%s)\r\n", m.Alias, m.Host, m.Port, m.Protocol)
			}
		}
	}

	// Hide cursor while selecting.
	fmt.Fprint(out, "\x1b[?25l")
	defer fmt.Fprint(out, "\x1b[?25h")

	render(false)
	buf := make([]byte, 16)
	for {
		n, err := os.Stdin.Read(buf)
		if err != nil || n == 0 {
			return ftpapp.Machine{}, errCLICanceled
		}
		b := buf[:n]
		switch {
		case b[0] == 3 || b[0] == 'q' || b[0] == 'Q': // Ctrl+C / q
			return ftpapp.Machine{}, errCLICanceled
		case b[0] == '\r' || b[0] == '\n': // Enter
			return matches[selected], nil
		case b[0] == 'k' || b[0] == 'K':
			selected = (selected - 1 + len(matches)) % len(matches)
			render(true)
		case b[0] == 'j' || b[0] == 'J':
			selected = (selected + 1) % len(matches)
			render(true)
		case b[0] == 0x1b:
			if n == 1 {
				// Standalone Escape cancels.
				return ftpapp.Machine{}, errCLICanceled
			}
			if n >= 3 && (b[1] == '[' || b[1] == 'O') {
				switch b[2] {
				case 'A': // Up arrow
					selected = (selected - 1 + len(matches)) % len(matches)
					render(true)
				case 'B': // Down arrow
					selected = (selected + 1) % len(matches)
					render(true)
				}
			}
		}
	}
}

// ParseInitialTarget extracts `--open-local`, `--open-machine`, `--open-folder` flags passed by CLI handoff.
func ParseInitialTarget(args []string) ftpapp.CLIOpenTarget {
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

// HasStartupFlag reports whether args[1:] contains flag.
func HasStartupFlag(args []string, flag string) bool {
	if len(args) < 2 {
		return false
	}
	for _, a := range args[1:] {
		if a == flag {
			return true
		}
	}
	return false
}
