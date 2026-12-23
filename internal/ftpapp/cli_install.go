package ftpapp

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf16"
)

// WSLDistroStatus reports whether `gink` is installed inside a WSL distribution.
type WSLDistroStatus struct {
	Name      string `json:"name"`
	Installed bool   `json:"installed"`
	Path      string `json:"path"`
}

// CLIStatus describes the current `gink` CLI installation state for the host OS (and WSL on Windows).
type CLIStatus struct {
	OS               string            `json:"os"`
	PrimaryInstalled bool              `json:"primaryInstalled"`
	PrimaryPath      string            `json:"primaryPath"`
	InPATH           bool              `json:"inPath"`
	WSLAvailable     bool              `json:"wslAvailable"`
	WSLDistros       []WSLDistroStatus `json:"wslDistros"`
}

func currentExecutablePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		return real, nil
	}
	return exe, nil
}

func unixCLIPaths() (preferred, fallback string) {
	home, _ := os.UserHomeDir()
	return "/usr/local/bin/gink", filepath.Join(home, ".local", "bin", "gink")
}

func windowsCLIBinDir() (string, error) {
	base := os.Getenv("LOCALAPPDATA")
	if strings.TrimSpace(base) == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, "AppData", "Local")
	}
	return filepath.Join(base, "Ginkgo", "bin"), nil
}

func pathContainsDir(dir string) bool {
	if dir == "" {
		return false
	}
	cleanTarget := filepath.Clean(dir)
	for _, entry := range filepath.SplitList(os.Getenv("PATH")) {
		if entry == "" {
			continue
		}
		clean := filepath.Clean(entry)
		if runtime.GOOS == "windows" {
			if strings.EqualFold(clean, cleanTarget) {
				return true
			}
		} else if clean == cleanTarget {
			return true
		}
	}
	return false
}

// GetCLIStatus checks whether `gink` is installed on the host OS and (on Windows) in WSL.
func GetCLIStatus() CLIStatus {
	st := CLIStatus{OS: runtime.GOOS}
	if runtime.GOOS == "windows" {
		if binDir, err := windowsCLIBinDir(); err == nil {
			cmdPath := filepath.Join(binDir, "gink.cmd")
			st.PrimaryPath = cmdPath
			if _, err := os.Stat(cmdPath); err == nil {
				st.PrimaryInstalled = true
			}
			st.InPATH = pathContainsDir(binDir)
		}
		distros := listWSLDistros()
		st.WSLAvailable = len(distros) > 0
		for _, d := range distros {
			installed, p := checkWSLCLI(d)
			st.WSLDistros = append(st.WSLDistros, WSLDistroStatus{
				Name:      d,
				Installed: installed,
				Path:      p,
			})
		}
		return st
	}

	pref, fb := unixCLIPaths()
	if _, err := os.Stat(pref); err == nil {
		st.PrimaryInstalled = true
		st.PrimaryPath = pref
		st.InPATH = pathContainsDir(filepath.Dir(pref))
		return st
	}
	if _, err := os.Stat(fb); err == nil {
		st.PrimaryInstalled = true
		st.PrimaryPath = fb
		st.InPATH = pathContainsDir(filepath.Dir(fb))
		return st
	}
	if isDirWritable(filepath.Dir(pref)) {
		st.PrimaryPath = pref
	} else {
		st.PrimaryPath = fb
	}
	st.InPATH = pathContainsDir(filepath.Dir(st.PrimaryPath))
	return st
}

func isDirWritable(dir string) bool {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return false
	}
	f, err := os.CreateTemp(dir, ".ginkgo-perm-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

// InstallCLI installs the `gink` command for the host OS (macOS/Linux shell wrapper or Windows PowerShell/CMD wrapper).
func InstallCLI() (string, error) {
	exe, err := currentExecutablePath()
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		return installWindowsCLI(exe)
	}
	pref, fb := unixCLIPaths()
	if isDirWritable(filepath.Dir(pref)) {
		if err := writeUnixCLIWrapper(pref, exe); err == nil {
			return pref, nil
		}
	}
	if err := writeUnixCLIWrapper(fb, exe); err != nil {
		return "", err
	}
	return fb, nil
}

// UninstallCLI removes the host OS `gink` command wrapper.
func UninstallCLI() error {
	if runtime.GOOS == "windows" {
		binDir, err := windowsCLIBinDir()
		if err != nil {
			return err
		}
		err = os.Remove(filepath.Join(binDir, "gink.cmd"))
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	pref, fb := unixCLIPaths()
	var lastErr error
	for _, p := range []string{pref, fb} {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			lastErr = err
		}
	}
	return lastErr
}

func writeUnixCLIWrapper(targetPath, exePath string) error {
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return err
	}
	quoted := "'" + strings.ReplaceAll(exePath, "'", `'\''`) + "'"
	script := fmt.Sprintf("#!/bin/sh\n# Ginkgo CLI wrapper\nexec %s --cli \"$@\"\n", quoted)
	return os.WriteFile(targetPath, []byte(script), 0o755)
}

func installWindowsCLI(exePath string) (string, error) {
	binDir, err := windowsCLIBinDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return "", err
	}
	cmdPath := filepath.Join(binDir, "gink.cmd")
	script := fmt.Sprintf("@echo off\r\n\"%s\" --cli %%*\r\n", exePath)
	if err := os.WriteFile(cmdPath, []byte(script), 0o644); err != nil {
		return "", err
	}
	_ = ensureWindowsUserPath(binDir)
	return cmdPath, nil
}

func ensureWindowsUserPath(binDir string) error {
	ps := fmt.Sprintf(
		`$dir = %q; $cur = [Environment]::GetEnvironmentVariable('Path','User'); if (-not $cur) { $cur = '' }; $parts = $cur -split ';' | Where-Object { $_ -ne '' }; if (-not ($parts | Where-Object { $_.TrimEnd('\') -ieq $dir.TrimEnd('\') })) { $next = ($parts + $dir) -join ';'; [Environment]::SetEnvironmentVariable('Path', $next, 'User') }`,
		binDir,
	)
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", ps)
	hideCommandWindow(cmd)
	return cmd.Run()
}

// --- Windows WSL CLI support ---

func decodeWSLOutput(raw []byte) string {
	// wsl.exe outputs UTF-16LE on Windows.
	if len(raw) >= 2 && bytes.IndexByte(raw, 0) >= 0 {
		if len(raw)%2 == 1 {
			raw = raw[:len(raw)-1]
		}
		u16 := make([]uint16, 0, len(raw)/2)
		for i := 0; i+1 < len(raw); i += 2 {
			v := uint16(raw[i]) | uint16(raw[i+1])<<8
			if v == 0 || v == 0xFEFF {
				continue
			}
			u16 = append(u16, v)
		}
		return string(utf16.Decode(u16))
	}
	return strings.TrimPrefix(string(bytes.ReplaceAll(raw, []byte{0}, nil)), "\uFEFF")
}

func parseWSLDistros(raw []byte) []string {
	text := decodeWSLOutput(raw)
	var distros []string
	for _, line := range strings.Split(text, "\n") {
		name := strings.TrimSpace(strings.Trim(line, "\r\x00\uFEFF"))
		if name == "" || strings.HasPrefix(name, "docker-desktop") {
			continue
		}
		distros = append(distros, name)
	}
	return distros
}

func listWSLDistros() []string {
	if runtime.GOOS != "windows" {
		return nil
	}
	cmd := exec.Command("wsl.exe", "-l", "-q")
	hideCommandWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	return parseWSLDistros(out)
}

func checkWSLCLI(distro string) (bool, string) {
	cmd := exec.Command("wsl.exe", "-d", distro, "--", "sh", "-c", `if [ -x "$HOME/.local/bin/gink" ]; then printf '%s' "$HOME/.local/bin/gink"; fi`)
	hideCommandWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return false, "~/.local/bin/gink"
	}
	p := strings.TrimSpace(string(out))
	if p != "" {
		return true, p
	}
	return false, "~/.local/bin/gink"
}

// windowsDriveToWSLPath converts a standard Windows drive path (e.g. C:\Users\a\Ginkgo.exe)
// into a WSL automount path (e.g. /mnt/c/Users/a/Ginkgo.exe).
func windowsDriveToWSLPath(winPath, mountRoot string) (string, bool) {
	p := strings.TrimSpace(winPath)
	p = strings.TrimPrefix(p, `\\?\`)
	if len(p) < 3 || p[1] != ':' || (p[2] != '\\' && p[2] != '/') {
		return "", false
	}
	drive := strings.ToLower(p[:1])
	if drive[0] < 'a' || drive[0] > 'z' {
		return "", false
	}
	rest := strings.ReplaceAll(p[3:], `\`, `/`)
	root := strings.TrimRight(mountRoot, "/")
	if root == "" {
		root = "/mnt"
	}
	return root + "/" + drive + "/" + strings.TrimLeft(rest, "/"), true
}

func runWSL(distro string, stdin string, args ...string) (stdoutStr, stderrStr string, err error) {
	fullArgs := append([]string{"-d", distro, "--"}, args...)
	cmd := exec.Command("wsl.exe", fullArgs...)
	hideCommandWindow(cmd)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	err = cmd.Run()
	return strings.TrimSpace(outBuf.String()), strings.TrimSpace(decodeWSLOutput(errBuf.Bytes())), err
}

func resolveWindowsExeInWSL(distro, exe string) (string, error) {
	cleanExe := strings.TrimPrefix(strings.TrimSpace(exe), `\\?\`)
	slashExe := strings.ReplaceAll(cleanExe, `\`, `/`)

	// Try wslpath -u with forward slashes first (avoids any backslash escaping issues), then raw path.
	// Read ONLY stdout (pure UTF-8 from Linux) so Windows wsl.exe UTF-16LE stderr warnings
	// (e.g. localhost proxy notices) never pollute the path or trigger UTF-16LE decoding.
	var lastDetail string
	for _, candidate := range []string{slashExe, cleanExe} {
		outStr, errStr, err := runWSL(distro, "", "wslpath", "-u", candidate)
		if err == nil && strings.HasPrefix(outStr, "/") && !strings.ContainsAny(outStr, "\r\n") {
			return outStr, nil
		}
		if errStr != "" {
			lastDetail = errStr
		} else if err != nil {
			lastDetail = err.Error()
		}
	}

	// Fallback: map standard Windows drive letter path directly to /mnt/<drive>/... and verify inside WSL.
	if fallback, ok := windowsDriveToWSLPath(cleanExe, "/mnt"); ok {
		if _, _, err := runWSL(distro, "", "test", "-f", fallback); err == nil {
			return fallback, nil
		}
	}

	if lastDetail != "" {
		return "", fmt.Errorf("无法转换 Windows 路径到 WSL: %s", lastDetail)
	}
	return "", errors.New("无法转换 Windows 路径到 WSL")
}

// InstallWSLCLI installs the `gink` wrapper inside a WSL distribution, mapping Linux paths
// to Windows UNC paths via `wslpath -w` and invoking the Windows Ginkgo.exe directly.
func InstallWSLCLI(distro string) (string, error) {
	if runtime.GOOS != "windows" {
		return "", errors.New("WSL 安装仅适用于 Windows")
	}
	distro = strings.TrimSpace(distro)
	if distro == "" {
		distros := listWSLDistros()
		if len(distros) == 0 {
			return "", errors.New("未检测到可用的 WSL 发行版")
		}
		distro = distros[0]
	}
	exe, err := currentExecutablePath()
	if err != nil {
		return "", err
	}
	wslExe, err := resolveWindowsExeInWSL(distro, exe)
	if err != nil {
		return "", err
	}

	quotedExe := "'" + strings.ReplaceAll(wslExe, "'", `'\''`) + "'"
	wrapper := fmt.Sprintf(`#!/bin/sh
# Ginkgo WSL CLI wrapper
EXE=%s
if [ "$#" -ge 1 ]; then
  TARGET=$(wslpath -w "$1" 2>/dev/null || printf '%%s' "$1")
  shift
  exec "$EXE" --cli "$TARGET" "$@"
else
  exec "$EXE" --cli
fi
`, quotedExe)

	installCmd := `mkdir -p "$HOME/.local/bin" && cat > "$HOME/.local/bin/gink" && chmod +x "$HOME/.local/bin/gink" && for rc in "$HOME/.bashrc" "$HOME/.zshrc" "$HOME/.profile"; do if [ -f "$rc" ] && ! grep -q '\.local/bin' "$rc"; then printf '\nexport PATH="$HOME/.local/bin:$PATH"\n' >> "$rc"; fi; done && printf '%s' "$HOME/.local/bin/gink"`
	outStr, errStr, err := runWSL(distro, wrapper, "sh", "-c", installCmd)
	if err != nil {
		if errStr != "" {
			return "", fmt.Errorf("写入 WSL CLI 失败: %s", errStr)
		}
		return "", fmt.Errorf("写入 WSL CLI 失败: %w", err)
	}
	installedPath := outStr
	if installedPath == "" || strings.ContainsAny(installedPath, "\r\n") {
		installedPath = "~/.local/bin/gink"
	}
	return installedPath, nil
}

// UninstallWSLCLI removes `~/.local/bin/gink` inside the specified WSL distribution.
func UninstallWSLCLI(distro string) error {
	if runtime.GOOS != "windows" {
		return nil
	}
	distro = strings.TrimSpace(distro)
	if distro == "" {
		return nil
	}
	cmd := exec.Command("wsl.exe", "-d", distro, "--", "sh", "-c", `rm -f "$HOME/.local/bin/gink"`)
	hideCommandWindow(cmd)
	return cmd.Run()
}

// RefreshInstalledCLI re-writes CLI wrappers ONLY where the user has already installed them.
// If the user never installed the CLI (or never installed it in a given WSL distro), it does nothing.
func RefreshInstalledCLI() {
	st := GetCLIStatus()
	if st.PrimaryInstalled {
		_, _ = InstallCLI()
	}
	if runtime.GOOS == "windows" {
		for _, d := range st.WSLDistros {
			if d.Installed {
				_, _ = InstallWSLCLI(d.Name)
			}
		}
	}
}
