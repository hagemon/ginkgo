package ftpapp

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

func normalizeZipFileName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return "", errors.New("无效的压缩包名称")
	}
	if !strings.HasSuffix(strings.ToLower(name), ".zip") {
		name += ".zip"
	}
	if name == ".zip" {
		return "", errors.New("无效的压缩包名称")
	}
	return name, nil
}

// zipLocal compresses the given local files/folders into <parentDir>/<zipName>.
func zipLocal(parentDir string, paths []string, zipName string) (string, error) {
	if len(paths) == 0 {
		return "", errors.New("未选择要压缩的项目")
	}
	name, err := normalizeZipFileName(zipName)
	if err != nil {
		return "", err
	}
	resolvedDir, err := normalizeLocalPath(parentDir)
	if err != nil {
		return "", err
	}
	targetPath := filepath.Join(resolvedDir, name)
	if _, err := os.Stat(targetPath); err == nil {
		return "", errors.New("目标压缩包已存在")
	}

	tmpFile, err := os.CreateTemp(resolvedDir, ".ginkgo-zip-*.part")
	if err != nil {
		return "", err
	}
	tmpPath := tmpFile.Name()
	success := false
	defer func() {
		if !success {
			_ = tmpFile.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	zw := zip.NewWriter(tmpFile)
	for _, raw := range paths {
		src, err := normalizeLocalPath(raw)
		if err != nil {
			_ = zw.Close()
			return "", err
		}
		info, err := os.Stat(src)
		if err != nil {
			_ = zw.Close()
			return "", err
		}
		base := filepath.Base(src)
		if !info.IsDir() {
			if err := addLocalFileToZip(zw, src, base, info); err != nil {
				_ = zw.Close()
				return "", err
			}
			continue
		}

		walkErr := filepath.WalkDir(src, func(p string, d fs.DirEntry, werr error) error {
			if werr != nil {
				return werr
			}
			if p == tmpPath || p == targetPath {
				return nil
			}
			rel, err := filepath.Rel(src, p)
			if err != nil {
				return err
			}
			var zipEntryPath string
			if rel == "." {
				zipEntryPath = base
			} else {
				zipEntryPath = path.Join(base, filepath.ToSlash(rel))
			}
			fi, err := d.Info()
			if err != nil {
				return err
			}
			if d.IsDir() {
				hdr, err := zip.FileInfoHeader(fi)
				if err != nil {
					return err
				}
				hdr.Name = strings.TrimSuffix(zipEntryPath, "/") + "/"
				_, err = zw.CreateHeader(hdr)
				return err
			}
			return addLocalFileToZip(zw, p, zipEntryPath, fi)
		})
		if walkErr != nil {
			_ = zw.Close()
			return "", walkErr
		}
	}

	if err := zw.Close(); err != nil {
		return "", err
	}
	if err := tmpFile.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmpPath, targetPath); err != nil {
		return "", err
	}
	success = true
	return targetPath, nil
}

func addLocalFileToZip(zw *zip.Writer, filePath, zipPath string, info fs.FileInfo) error {
	hdr, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	hdr.Name = zipPath
	hdr.Method = zip.Deflate
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		return err
	}
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(w, f)
	return err
}

// zipRemote streams the selected remote files/folders into a temporary local zip
// archive and uploads the finished zip back into parentDir on the remote server.
func zipRemote(ctx context.Context, client RemoteClient, parentDir string, entries []FileEntry, zipName string) (string, error) {
	if len(entries) == 0 {
		return "", errors.New("未选择要压缩的项目")
	}
	name, err := normalizeZipFileName(zipName)
	if err != nil {
		return "", err
	}
	resolvedParent := client.ResolvePath(parentDir)
	targetPath := path.Join(resolvedParent, name)
	if _, err := client.Stat(targetPath); err == nil {
		return "", errors.New("目标压缩包已存在")
	}

	tmpFile, err := os.CreateTemp("", "ginkgo-remote-zip-*.zip")
	if err != nil {
		return "", err
	}
	tmpPath := tmpFile.Name()
	defer func() {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
	}()

	zw := zip.NewWriter(tmpFile)

	var addRemote func(entry FileEntry, prefix string) error
	addRemote = func(entry FileEntry, prefix string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		entryZipPath := entry.Name
		if prefix != "" {
			entryZipPath = path.Join(prefix, entry.Name)
		}
		if entry.IsDir {
			hdr := &zip.FileHeader{
				Name:   strings.TrimSuffix(entryZipPath, "/") + "/",
				Method: zip.Store,
			}
			if entry.ModTime > 0 {
				hdr.Modified = time.UnixMilli(entry.ModTime)
			}
			if _, err := zw.CreateHeader(hdr); err != nil {
				return err
			}
			listing, err := client.List(entry.Path)
			if err != nil {
				return err
			}
			for _, child := range listing.Entries {
				if err := addRemote(child, entryZipPath); err != nil {
					return err
				}
			}
			return nil
		}

		hdr := &zip.FileHeader{
			Name:   entryZipPath,
			Method: zip.Deflate,
		}
		if entry.ModTime > 0 {
			hdr.Modified = time.UnixMilli(entry.ModTime)
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		_, err = client.Download(ctx, entry.Path, w, nil)
		return err
	}

	for _, e := range entries {
		if err := addRemote(e, ""); err != nil {
			_ = zw.Close()
			return "", err
		}
	}

	if err := zw.Close(); err != nil {
		return "", err
	}
	if _, err := tmpFile.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	if err := client.Upload(ctx, targetPath, tmpFile); err != nil {
		return "", err
	}
	return targetPath, nil
}
