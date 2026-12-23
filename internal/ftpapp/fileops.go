package ftpapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func uniqueLocalCopyPath(dstDir, origName string, isDir bool) string {
	candidate := filepath.Join(dstDir, origName)
	if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
		return candidate
	}
	base, ext := origName, ""
	if !isDir {
		if e := filepath.Ext(origName); e != "" && len(e) < len(origName) {
			base = strings.TrimSuffix(origName, e)
			ext = e
		}
	}
	first := filepath.Join(dstDir, base+" copy"+ext)
	if _, err := os.Stat(first); errors.Is(err, os.ErrNotExist) {
		return first
	}
	for i := 2; i < 1000; i++ {
		p := filepath.Join(dstDir, fmt.Sprintf("%s copy %d%s", base, i, ext))
		if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
			return p
		}
	}
	return filepath.Join(dstDir, fmt.Sprintf("%s-%s%s", base, newID()[:6], ext))
}

func uniqueRemoteCopyPath(existing map[string]bool, dstDir, origName string, isDir bool) string {
	if !existing[origName] {
		return path.Join(dstDir, origName)
	}
	base, ext := origName, ""
	if !isDir {
		if e := path.Ext(origName); e != "" && len(e) < len(origName) {
			base = strings.TrimSuffix(origName, e)
			ext = e
		}
	}
	name := base + " copy" + ext
	if !existing[name] {
		return path.Join(dstDir, name)
	}
	for i := 2; i < 1000; i++ {
		name = fmt.Sprintf("%s copy %d%s", base, i, ext)
		if !existing[name] {
			return path.Join(dstDir, name)
		}
	}
	return path.Join(dstDir, fmt.Sprintf("%s-%s%s", base, newID()[:6], ext))
}

func isSameOrSubLocalDir(src, dstDir string) bool {
	rel, err := filepath.Rel(src, dstDir)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, ".."+string(os.PathSeparator)) && rel != "..")
}

func isSameOrSubRemoteDir(src, dstDir string) bool {
	s := path.Clean(src)
	d := path.Clean(dstDir)
	return d == s || strings.HasPrefix(d, s+"/")
}

func copyLocalDirRecursive(srcDir, dstDir string) error {
	info, err := os.Stat(srcDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dstDir, info.Mode().Perm()); err != nil {
		return err
	}
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return err
	}
	for _, de := range entries {
		srcChild := filepath.Join(srcDir, de.Name())
		dstChild := filepath.Join(dstDir, de.Name())
		fi, err := de.Info()
		if err != nil {
			return err
		}
		if de.IsDir() {
			if err := copyLocalDirRecursive(srcChild, dstChild); err != nil {
				return err
			}
			continue
		}
		if err := copyFile(srcChild, dstChild, fi.Mode().Perm()); err != nil {
			return err
		}
	}
	return nil
}

// copyLocal copies one or more local files/folders into targetDir.
// If pasting into the same directory, auto-generates a unique " copy" name;
// if pasting into a different directory, overwrites when overwrite=true.
func copyLocal(paths []string, targetDir string) error {
	dstDir, err := normalizeLocalPath(targetDir)
	if err != nil {
		return err
	}
	if st, err := os.Stat(dstDir); err != nil || !st.IsDir() {
		return errors.New("目标目录不存在")
	}

	for _, raw := range paths {
		src, err := normalizeLocalPath(raw)
		if err != nil {
			return err
		}
		info, err := os.Stat(src)
		if err != nil {
			return err
		}
		if info.IsDir() && isSameOrSubLocalDir(src, dstDir) && filepath.Dir(src) != dstDir {
			return fmt.Errorf("不能将文件夹「%s」复制到其子目录中", filepath.Base(src))
		}
		var dstPath string
		if filepath.Dir(src) == dstDir {
			dstPath = uniqueLocalCopyPath(dstDir, filepath.Base(src), info.IsDir())
		} else {
			dstPath = filepath.Join(dstDir, filepath.Base(src))
			if _, statErr := os.Stat(dstPath); statErr == nil {
				_ = os.RemoveAll(dstPath)
			}
		}
		if info.IsDir() {
			if err := copyLocalDirRecursive(src, dstPath); err != nil {
				return err
			}
		} else {
			if err := copyFile(src, dstPath, info.Mode().Perm()); err != nil {
				return err
			}
		}
	}
	return nil
}

// moveLocal moves one or more local files/folders into targetDir (supporting cross-device fallback).
func moveLocal(paths []string, targetDir string) error {
	dstDir, err := normalizeLocalPath(targetDir)
	if err != nil {
		return err
	}
	if st, err := os.Stat(dstDir); err != nil || !st.IsDir() {
		return errors.New("目标目录不存在")
	}

	for _, raw := range paths {
		src, err := normalizeLocalPath(raw)
		if err != nil {
			return err
		}
		if filepath.Dir(src) == dstDir {
			continue
		}
		info, err := os.Stat(src)
		if err != nil {
			return err
		}
		if info.IsDir() && isSameOrSubLocalDir(src, dstDir) {
			return fmt.Errorf("不能将文件夹「%s」移动到其自身或子目录中", filepath.Base(src))
		}
		dstPath := filepath.Join(dstDir, filepath.Base(src))
		if dstPath == src {
			continue
		}
		if _, statErr := os.Stat(dstPath); statErr == nil {
			_ = os.RemoveAll(dstPath)
		}
		if err := os.Rename(src, dstPath); err != nil {
			// Cross-device move fallback (e.g. different drives or WSL <-> NTFS).
			if info.IsDir() {
				if cerr := copyLocalDirRecursive(src, dstPath); cerr != nil {
					return cerr
				}
			} else {
				if cerr := copyFile(src, dstPath, info.Mode().Perm()); cerr != nil {
					return cerr
				}
			}
			if rerr := os.RemoveAll(src); rerr != nil {
				return rerr
			}
		}
	}
	return nil
}

// copyRemote duplicates one or more remote files/folders into targetDir on the same remote client.
func copyRemote(ctx context.Context, client RemoteClient, entries []FileEntry, targetDir string) error {
	dstDir := client.ResolvePath(targetDir)
	listing, err := client.List(dstDir)
	if err != nil {
		return err
	}
	existing := make(map[string]bool, len(listing.Entries))
	for _, e := range listing.Entries {
		existing[e.Name] = true
	}

	var copyOne func(src FileEntry, dstPath string) error
	copyOne = func(src FileEntry, dstPath string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if src.IsDir {
			if err := client.MkdirAll(dstPath); err != nil {
				return err
			}
			sub, err := client.List(src.Path)
			if err != nil {
				return err
			}
			for _, child := range sub.Entries {
				if err := copyOne(child, path.Join(dstPath, child.Name)); err != nil {
					return err
				}
			}
			return nil
		}

		tmp, err := os.CreateTemp("", "ginkgo-rcopy-*")
		if err != nil {
			return err
		}
		tmpPath := tmp.Name()
		defer func() {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
		}()

		if _, err := client.Download(ctx, src.Path, tmp, nil); err != nil {
			return err
		}
		if _, err := tmp.Seek(0, io.SeekStart); err != nil {
			return err
		}
		return client.Upload(ctx, dstPath, tmp)
	}

	for _, e := range entries {
		srcPath := client.ResolvePath(e.Path)
		e.Path = srcPath
		if e.IsDir && isSameOrSubRemoteDir(srcPath, dstDir) && path.Dir(srcPath) != dstDir {
			return fmt.Errorf("不能将文件夹「%s」复制到其子目录中", e.Name)
		}
		var dstPath string
		if path.Dir(srcPath) == dstDir {
			dstPath = uniqueRemoteCopyPath(existing, dstDir, e.Name, e.IsDir)
			existing[path.Base(dstPath)] = true
		} else {
			dstPath = path.Join(dstDir, e.Name)
		}
		if err := copyOne(e, dstPath); err != nil {
			return err
		}
	}
	return nil
}

// moveRemote moves one or more remote files/folders into targetDir via server-side Rename.
func moveRemote(client RemoteClient, entries []FileEntry, targetDir string) error {
	dstDir := client.ResolvePath(targetDir)
	for _, e := range entries {
		srcPath := client.ResolvePath(e.Path)
		if path.Dir(srcPath) == dstDir {
			continue
		}
		if e.IsDir && isSameOrSubRemoteDir(srcPath, dstDir) {
			return fmt.Errorf("不能将文件夹「%s」移动到其自身或子目录中", e.Name)
		}
		dstPath := path.Join(dstDir, path.Base(srcPath))
		if dstPath == srcPath {
			continue
		}
		if err := client.Rename(srcPath, dstPath); err != nil {
			return err
		}
	}
	return nil
}

// checkLocalTargetConflicts reports item names that already exist in targetDir
// (ignoring items already residing in targetDir).
func checkLocalTargetConflicts(paths []string, targetDir string) ([]string, error) {
	dstDir, err := normalizeLocalPath(targetDir)
	if err != nil {
		return nil, err
	}
	var conflicts []string
	seen := map[string]bool{}
	for _, raw := range paths {
		src, err := normalizeLocalPath(raw)
		if err != nil {
			continue
		}
		if filepath.Dir(src) == dstDir {
			continue
		}
		name := filepath.Base(src)
		if seen[name] {
			continue
		}
		if _, err := os.Stat(filepath.Join(dstDir, name)); err == nil {
			seen[name] = true
			conflicts = append(conflicts, name)
		}
	}
	return conflicts, nil
}

var _ fs.FileMode
