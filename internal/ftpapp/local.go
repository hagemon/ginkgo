package ftpapp

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func normalizeLocalPath(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if strings.HasPrefix(p, `\\`) {
		return filepath.Clean(p), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	if p == "" || p == "~" {
		if home == "" {
			return "", errors.New("无法获取本地用户目录")
		}
		return filepath.Clean(home), nil
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if home == "" {
			return "", errors.New("无法获取本地用户目录")
		}
		p = filepath.Join(home, p[2:])
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p), nil
	}
	return filepath.Clean(abs), nil
}

func listLocalDir(raw string) (ListResult, error) {
	resolved, err := normalizeLocalPath(raw)
	if err != nil {
		return ListResult{}, err
	}

	// If the typed path points to an existing file, remember it so the UI can
	// highlight it after jumping to its parent directory. If it points to a
	// non-existent subpath, fall back to the nearest existing ancestor directory.
	var highlightFile string
	if info, statErr := os.Stat(resolved); statErr == nil && !info.IsDir() {
		highlightFile = resolved
	}

	target := resolved
	for {
		info, statErr := os.Stat(target)
		if statErr == nil && info.IsDir() {
			break
		}
		parent := filepath.Dir(target)
		if parent == target {
			return ListResult{}, errors.New("无法访问目标路径")
		}
		target = parent
	}
	resolved = target

	dirEntries, err := os.ReadDir(resolved)
	if err != nil {
		return ListResult{}, err
	}

	entries := make([]FileEntry, 0, len(dirEntries))
	for _, de := range dirEntries {
		name := de.Name()
		fullPath := filepath.Join(resolved, name)
		fi, statErr := de.Info()
		isDir := de.IsDir()
		var size int64
		var modTime int64
		var mode string
		if statErr == nil {
			if fi.Mode()&os.ModeSymlink != 0 {
				if targetInfo, err := os.Stat(fullPath); err == nil {
					isDir = targetInfo.IsDir()
					size = targetInfo.Size()
					modTime = targetInfo.ModTime().UnixMilli()
					mode = targetInfo.Mode().String()
				}
			}
			if modTime == 0 {
				size = fi.Size()
				modTime = fi.ModTime().UnixMilli()
				mode = fi.Mode().String()
			}
		}
		entries = append(entries, FileEntry{
			Name:    name,
			Path:    fullPath,
			IsDir:   isDir,
			Size:    size,
			ModTime: modTime,
			Mode:    mode,
		})
	}

	sortFileEntries(entries)

	var highlightPath string
	if highlightFile != "" {
		wantBase := filepath.Base(highlightFile)
		for _, e := range entries {
			if !e.IsDir && e.Path == highlightFile {
				highlightPath = e.Path
				break
			}
		}
		// Case-insensitive match fallback for macOS/Windows filesystems.
		if highlightPath == "" {
			for _, e := range entries {
				if !e.IsDir && strings.EqualFold(e.Name, wantBase) {
					highlightPath = e.Path
					break
				}
			}
		}
	}

	parent := filepath.Dir(resolved)
	if parent == resolved {
		parent = ""
	}
	return ListResult{
		Path:          resolved,
		Parent:        parent,
		Entries:       entries,
		HighlightPath: highlightPath,
	}, nil
}

func renameLocal(oldPath, newName string) error {
	name := strings.TrimSpace(newName)
	if name == "" || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return errors.New("无效的名称")
	}
	resolved, err := normalizeLocalPath(oldPath)
	if err != nil {
		return err
	}
	dst := filepath.Join(filepath.Dir(resolved), name)
	if dst == resolved {
		return nil
	}
	if _, err := os.Stat(dst); err == nil {
		return errors.New("目标名称已存在")
	}
	return os.Rename(resolved, dst)
}

func deleteLocal(paths []string) error {
	for _, raw := range paths {
		resolved, err := normalizeLocalPath(raw)
		if err != nil {
			return err
		}
		if err := os.RemoveAll(resolved); err != nil {
			return err
		}
	}
	return nil
}

func createLocalDir(parentDir, name string) error {
	cleanName := strings.TrimSpace(name)
	if cleanName == "" || strings.ContainsAny(cleanName, `/\`) || cleanName == "." || cleanName == ".." {
		return errors.New("无效的文件夹名称")
	}
	resolved, err := normalizeLocalPath(parentDir)
	if err != nil {
		return err
	}
	return os.Mkdir(filepath.Join(resolved, cleanName), 0o755)
}

func completeLocalDirs(input string, showHidden bool) []string {
	raw := strings.TrimSpace(input)
	if raw == "" {
		return nil
	}
	sep := string(os.PathSeparator)
	var parentRaw, prefix string
	if strings.HasSuffix(raw, "/") || strings.HasSuffix(raw, `\`) {
		parentRaw = raw
		prefix = ""
	} else {
		idx := strings.LastIndexAny(raw, `/\`)
		if idx < 0 {
			return nil
		}
		parentRaw = raw[:idx+1]
		prefix = raw[idx+1:]
	}

	parentDir, err := normalizeLocalPath(parentRaw)
	if err != nil {
		return nil
	}
	dirEntries, err := os.ReadDir(parentDir)
	if err != nil {
		return nil
	}

	lowerPrefix := strings.ToLower(prefix)
	wantHidden := showHidden || strings.HasPrefix(prefix, ".")
	var matches []string
	for _, de := range dirEntries {
		name := de.Name()
		if !wantHidden && IsHiddenFileName(name) {
			continue
		}
		if lowerPrefix != "" && !strings.HasPrefix(strings.ToLower(name), lowerPrefix) {
			continue
		}
		full := filepath.Join(parentDir, name)
		isDir := de.IsDir()
		if !isDir && de.Type()&os.ModeSymlink != 0 {
			if fi, err := os.Stat(full); err == nil && fi.IsDir() {
				isDir = true
			}
		}
		if !isDir {
			continue
		}
		matches = append(matches, full+sep)
	}
	sort.Slice(matches, func(i, j int) bool {
		return strings.ToLower(matches[i]) < strings.ToLower(matches[j])
	})
	if len(matches) > 12 {
		matches = matches[:12]
	}
	return matches
}

func sortFileEntries(entries []FileEntry) {
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		li := strings.ToLower(entries[i].Name)
		lj := strings.ToLower(entries[j].Name)
		if li != lj {
			return li < lj
		}
		return entries[i].Name < entries[j].Name
	})
}
