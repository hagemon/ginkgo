package ftpapp

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// ApplyUpdateAndRelaunch downloads the platform release asset, stages a safe in-place
// replacement + relaunch helper passing --post-update-refresh-cli, and returns nil
// when the caller should quit immediately so the replacement completes.
func ApplyUpdateAndRelaunch(ctx context.Context, downloadURL, assetName string, onProgress func(downloaded, total int64)) error {
	if strings.TrimSpace(downloadURL) == "" {
		return errors.New("未找到当前平台对应的安装包")
	}

	tmpDir, err := os.MkdirTemp("", "ginkgo-update-*")
	if err != nil {
		return err
	}
	keepTmp := false
	defer func() {
		if !keepTmp {
			_ = os.RemoveAll(tmpDir)
		}
	}()

	name := sanitizePreviewFileName(assetName)
	if name == "preview.bin" {
		name = "update.bin"
	}
	dlPath := filepath.Join(tmpDir, name)
	if err := downloadUpdateFile(ctx, downloadURL, dlPath, onProgress); err != nil {
		return err
	}

	switch runtime.GOOS {
	case "darwin":
		if err := stageDarwinUpdate(tmpDir, dlPath); err != nil {
			return err
		}
		keepTmp = true
		return nil
	case "windows":
		if err := stageWindowsUpdate(tmpDir, dlPath); err != nil {
			return err
		}
		keepTmp = true
		return nil
	case "linux":
		return stageLinuxUpdate(tmpDir, dlPath)
	default:
		return errors.New("当前系统暂不支持自动更新，请前往下载页面手动更新")
	}
}

func downloadUpdateFile(ctx context.Context, url, dstPath string, onProgress func(downloaded, total int64)) error {
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Ginkgo-Updater")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载更新包失败 (HTTP %d)", resp.StatusCode)
	}

	f, err := os.Create(dstPath)
	if err != nil {
		return err
	}

	total := resp.ContentLength
	var downloaded int64
	buf := make([]byte, 32*1024)
	lastEmit := time.Time{}

	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				_ = f.Close()
				return werr
			}
			downloaded += int64(n)
			if onProgress != nil && (lastEmit.IsZero() || time.Since(lastEmit) >= 80*time.Millisecond) {
				onProgress(downloaded, total)
				lastEmit = time.Now()
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			_ = f.Close()
			return readErr
		}
	}
	if onProgress != nil {
		onProgress(downloaded, total)
	}
	return f.Close()
}

func darwinBundleFromExe(exe string) string {
	const marker = ".app/Contents/MacOS/"
	idx := strings.Index(exe, marker)
	if idx < 0 {
		return ""
	}
	return exe[:idx+4]
}

func stageDarwinUpdate(tmpDir, dmgPath string) error {
	exe, err := currentExecutablePath()
	if err != nil {
		return err
	}
	bundle := darwinBundleFromExe(exe)
	if bundle == "" {
		return errors.New("当前不是从 .app 应用包运行，请点击前往下载手动更新")
	}
	if !isDirWritable(filepath.Dir(bundle)) {
		return fmt.Errorf("没有权限写入 %s，请手动下载更新", filepath.Dir(bundle))
	}

	mntDir := filepath.Join(tmpDir, "mnt")
	if err := os.MkdirAll(mntDir, 0o755); err != nil {
		return err
	}
	if out, err := exec.Command("hdiutil", "attach", "-nobrowse", "-quiet", "-mountpoint", mntDir, dmgPath).CombinedOutput(); err != nil {
		return fmt.Errorf("挂载更新镜像失败: %s", strings.TrimSpace(string(out)))
	}

	srcApp := filepath.Join(mntDir, "Ginkgo.app")
	if st, err := os.Stat(srcApp); err != nil || !st.IsDir() {
		_ = exec.Command("hdiutil", "detach", "-quiet", mntDir).Run()
		return errors.New("更新镜像中未找到 Ginkgo.app")
	}

	scriptPath := filepath.Join(tmpDir, "apply.sh")
	pid := os.Getpid()
	script := fmt.Sprintf(`#!/bin/sh
PID=%d
BUNDLE=%s
SRC=%s
MNT=%s
TMPDIR=%s

i=0
while kill -0 "$PID" 2>/dev/null && [ "$i" -lt 150 ]; do
  sleep 0.1
  i=$((i + 1))
done

BAK="${BUNDLE}.old.$$"
if mv "$BUNDLE" "$BAK"; then
  if ditto "$SRC" "$BUNDLE"; then
    rm -rf "$BAK"
  else
    rm -rf "$BUNDLE"
    mv "$BAK" "$BUNDLE"
  fi
fi

hdiutil detach -quiet "$MNT" 2>/dev/null || true
rm -rf "$TMPDIR"
open -n "$BUNDLE" --args --post-update-refresh-cli
`, pid, shSingleQuote(bundle), shSingleQuote(srcApp), shSingleQuote(mntDir), shSingleQuote(tmpDir))

	if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
		_ = exec.Command("hdiutil", "detach", "-quiet", mntDir).Run()
		return err
	}
	cmd := exec.Command("/bin/sh", scriptPath)
	if err := cmd.Start(); err != nil {
		_ = exec.Command("hdiutil", "detach", "-quiet", mntDir).Run()
		return err
	}
	_ = cmd.Process.Release()
	return nil
}

func stageWindowsUpdate(tmpDir, downloadedExe string) error {
	exe, err := currentExecutablePath()
	if err != nil {
		return err
	}
	if !isDirWritable(filepath.Dir(exe)) {
		return fmt.Errorf("没有权限写入 %s，请手动下载更新", filepath.Dir(exe))
	}
	staged := exe + ".new"
	if err := copyFile(downloadedExe, staged, 0o755); err != nil {
		return err
	}

	psPath := filepath.Join(tmpDir, "apply.ps1")
	ps := fmt.Sprintf(`$pidToWait = %d
$exe = %q
$staged = %q
$tmp = %q
try { Wait-Process -Id $pidToWait -Timeout 15 -ErrorAction SilentlyContinue } catch {}
Start-Sleep -Milliseconds 300
$bak = "$exe.old"
try {
  if (Test-Path $bak) { Remove-Item -Force $bak -ErrorAction SilentlyContinue }
  Move-Item -Force $exe $bak
  Move-Item -Force $staged $exe
  Remove-Item -Force $bak -ErrorAction SilentlyContinue
} catch {
  if ((Test-Path $bak) -and -not (Test-Path $exe)) { Move-Item -Force $bak $exe }
}
Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
Start-Process -FilePath $exe -ArgumentList "--post-update-refresh-cli"
`, os.Getpid(), exe, staged, tmpDir)

	if err := os.WriteFile(psPath, []byte(ps), 0o644); err != nil {
		_ = os.Remove(staged)
		return err
	}
	cmd := exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-ExecutionPolicy", "Bypass", "-File", psPath)
	hideCommandWindow(cmd)
	if err := cmd.Start(); err != nil {
		_ = os.Remove(staged)
		return err
	}
	_ = cmd.Process.Release()
	return nil
}

func stageLinuxUpdate(tmpDir, zipPath string) error {
	exe, err := currentExecutablePath()
	if err != nil {
		return err
	}
	if !isDirWritable(filepath.Dir(exe)) {
		return fmt.Errorf("没有权限写入 %s，请手动下载更新", filepath.Dir(exe))
	}

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("解压更新包失败: %w", err)
	}
	defer zr.Close()

	var targetFile *zip.File
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if strings.EqualFold(filepath.Base(f.Name), "ginkgo") {
			targetFile = f
			break
		}
		if targetFile == nil {
			targetFile = f
		}
	}
	if targetFile == nil {
		return errors.New("更新压缩包中未找到可执行文件")
	}

	rc, err := targetFile.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	newBin := filepath.Join(filepath.Dir(exe), fmt.Sprintf(".ginkgo.update.%d", os.Getpid()))
	out, err := os.OpenFile(newBin, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, rc); err != nil {
		_ = out.Close()
		_ = os.Remove(newBin)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(newBin)
		return err
	}

	if err := os.Rename(newBin, exe); err != nil {
		_ = os.Remove(newBin)
		return err
	}

	cmd := exec.Command(exe, "--post-update-refresh-cli")
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return nil
}

func copyFile(src, dst string, perm os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return err
	}
	return out.Close()
}

func shSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
