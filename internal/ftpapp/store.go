package ftpapp

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
)

const (
	defaultSidebarWidth = 248
	minSidebarWidth     = 190
	maxSidebarWidth     = 420
	defaultGitHubRepo   = "hagemon/ginkgo"
)

type configStore struct {
	mu   sync.RWMutex
	path string
	cfg  AppConfig
}

func newConfigStore(dir string) (*configStore, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	home, _ := os.UserHomeDir()
	if home == "" {
		home = "."
	}
	s := &configStore{
		path: filepath.Join(dir, "config.json"),
		cfg: AppConfig{
			DefaultLocalDir: home,
			GitHubRepo:      defaultGitHubRepo,
			SidebarWidth:    defaultSidebarWidth,
			Theme:           "system",
			Language:        "zh-CN",
			Icon:            "default",
			CloseAction:     "quit",
			Machines:        []Machine{},
		},
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *configStore) load() error {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var cfg AppConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return err
	}
	home, _ := os.UserHomeDir()
	if strings.TrimSpace(cfg.DefaultLocalDir) == "" {
		cfg.DefaultLocalDir = home
	}
	if strings.TrimSpace(cfg.GitHubRepo) == "" {
		cfg.GitHubRepo = defaultGitHubRepo
	}
	if cfg.SidebarWidth < minSidebarWidth || cfg.SidebarWidth > maxSidebarWidth {
		cfg.SidebarWidth = defaultSidebarWidth
	}
	cfg.Theme = normalizeTheme(cfg.Theme)
	cfg.Language = normalizeLanguage(cfg.Language)
	cfg.Icon = normalizeIcon(cfg.Icon)
	cfg.CloseAction = normalizeCloseAction(cfg.CloseAction)
	if cfg.Machines == nil {
		cfg.Machines = []Machine{}
	}
	for i := range cfg.Machines {
		if cfg.Machines[i].Protocol == "" {
			cfg.Machines[i].Protocol = ProtocolFTP
		}
		if cfg.Machines[i].Port <= 0 {
			cfg.Machines[i].Port = defaultPort(cfg.Machines[i].Protocol)
		}
		if len(cfg.Machines[i].Folders) == 0 {
			cfg.Machines[i].Folders = []PresetFolder{{
				ID:   newID(),
				Name: folderDisplayName("~", ""),
				Path: "~",
			}}
		}
	}
	s.cfg = cfg
	return nil
}

func (s *configStore) saveLocked() error {
	data, err := json.MarshalIndent(s.cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *configStore) snapshot() AppConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneConfig(s.cfg)
}

func (s *configStore) getMachine(id string) (Machine, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, m := range s.cfg.Machines {
		if m.ID == id {
			return cloneMachine(m), true
		}
	}
	return Machine{}, false
}

func (s *configStore) setDefaultLocalDir(dir string) (AppConfig, error) {
	resolved, err := normalizeLocalPath(dir)
	if err != nil {
		return AppConfig{}, err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return AppConfig{}, err
	}
	if !info.IsDir() {
		return AppConfig{}, errors.New("所选路径不是文件夹")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.DefaultLocalDir = resolved
	if err := s.saveLocked(); err != nil {
		return AppConfig{}, err
	}
	return cloneConfig(s.cfg), nil
}

func (s *configStore) setSidebarState(hidden bool, width int) (AppConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.SidebarHidden = hidden
	if width > 0 {
		if width < minSidebarWidth {
			width = minSidebarWidth
		}
		if width > maxSidebarWidth {
			width = maxSidebarWidth
		}
		s.cfg.SidebarWidth = width
	}
	if err := s.saveLocked(); err != nil {
		return AppConfig{}, err
	}
	return cloneConfig(s.cfg), nil
}

func (s *configStore) setAppearance(theme, language string) (AppConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if theme != "" {
		s.cfg.Theme = normalizeTheme(theme)
	}
	if language != "" {
		s.cfg.Language = normalizeLanguage(language)
	}
	if err := s.saveLocked(); err != nil {
		return AppConfig{}, err
	}
	return cloneConfig(s.cfg), nil
}

func normalizeTheme(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "dark":
		return "dark"
	case "light":
		return "light"
	default:
		return "system"
	}
}

func normalizeLanguage(lang string) string {
	switch strings.TrimSpace(lang) {
	case "zh-TW":
		return "zh-TW"
	case "en":
		return "en"
	default:
		return "zh-CN"
	}
}

func (s *configStore) setAppIcon(icon string) (AppConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.Icon = normalizeIcon(icon)
	if err := s.saveLocked(); err != nil {
		return AppConfig{}, err
	}
	return cloneConfig(s.cfg), nil
}

func normalizeIcon(v string) string {
	if strings.ToLower(strings.TrimSpace(v)) == "dotmatrix" {
		return "dotmatrix"
	}
	return "default"
}

func (s *configStore) setCloseAction(action string) (AppConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.CloseAction = normalizeCloseAction(action)
	if err := s.saveLocked(); err != nil {
		return AppConfig{}, err
	}
	return cloneConfig(s.cfg), nil
}

func normalizeCloseAction(v string) string {
	if strings.ToLower(strings.TrimSpace(v)) == "tray" {
		return "tray"
	}
	return "quit"
}

func (s *configStore) setGitHubRepo(repo string) (AppConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.GitHubRepo = strings.TrimSpace(repo)
	if err := s.saveLocked(); err != nil {
		return AppConfig{}, err
	}
	return cloneConfig(s.cfg), nil
}

func (s *configStore) addMachine(req AddMachineRequest) (Machine, error) {
	alias := strings.TrimSpace(req.Alias)
	if alias == "" {
		return Machine{}, errors.New("机器别名不能为空")
	}
	folderName := strings.TrimSpace(req.FolderName)
	if folderName == "" {
		return Machine{}, errors.New("目录显示名不能为空")
	}
	host := strings.TrimSpace(req.Host)
	if host == "" {
		return Machine{}, errors.New("主机地址不能为空")
	}
	defaultDir := strings.TrimSpace(req.DefaultDir)
	if defaultDir == "" {
		return Machine{}, errors.New("默认目录不能为空")
	}
	proto := normalizeProtocol(req.Protocol)
	port := req.Port
	if port <= 0 {
		port = defaultPort(proto)
	}

	cleanDir := cleanPresetPath(defaultDir)

	s.mu.Lock()
	defer s.mu.Unlock()

	// If a machine with the exact same alias AND host/IP already exists,
	// merge by adding the directory into that existing machine.
	for i := range s.cfg.Machines {
		if s.cfg.Machines[i].Alias == alias && strings.EqualFold(s.cfg.Machines[i].Host, host) {
			for _, existing := range s.cfg.Machines[i].Folders {
				if existing.Path == cleanDir {
					return Machine{}, errors.New("该预设目录已存在")
				}
			}
			s.cfg.Machines[i].Folders = append(s.cfg.Machines[i].Folders, PresetFolder{
				ID:   newID(),
				Name: folderName,
				Path: cleanDir,
			})
			s.cfg.Machines[i].Collapsed = false
			if err := s.saveLocked(); err != nil {
				return Machine{}, err
			}
			return cloneMachine(s.cfg.Machines[i]), nil
		}
	}

	m := Machine{
		ID:         newID(),
		Alias:      alias,
		Protocol:   proto,
		Host:       host,
		Port:       port,
		Username:   strings.TrimSpace(req.Username),
		Password:   req.Password,
		PrivateKey: strings.TrimSpace(req.PrivateKey),
		Folders: []PresetFolder{
			{
				ID:   newID(),
				Name: folderName,
				Path: cleanDir,
			},
		},
	}

	s.cfg.Machines = append(s.cfg.Machines, m)
	if err := s.saveLocked(); err != nil {
		return Machine{}, err
	}
	return cloneMachine(m), nil
}

func (s *configStore) updateMachine(req UpdateMachineRequest) (Machine, error) {
	alias := strings.TrimSpace(req.Alias)
	if alias == "" {
		return Machine{}, errors.New("机器别名不能为空")
	}
	host := strings.TrimSpace(req.Host)
	if host == "" {
		return Machine{}, errors.New("主机地址不能为空")
	}
	proto := normalizeProtocol(req.Protocol)
	port := req.Port
	if port <= 0 {
		port = defaultPort(proto)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.cfg.Machines {
		if s.cfg.Machines[i].ID == req.ID {
			s.cfg.Machines[i].Alias = alias
			s.cfg.Machines[i].Protocol = proto
			s.cfg.Machines[i].Host = host
			s.cfg.Machines[i].Port = port
			s.cfg.Machines[i].Username = strings.TrimSpace(req.Username)
			s.cfg.Machines[i].Password = req.Password
			s.cfg.Machines[i].PrivateKey = strings.TrimSpace(req.PrivateKey)
			if err := s.saveLocked(); err != nil {
				return Machine{}, err
			}
			return cloneMachine(s.cfg.Machines[i]), nil
		}
	}
	return Machine{}, errors.New("未找到对应机器")
}

func (s *configStore) deleteMachine(machineID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, m := range s.cfg.Machines {
		if m.ID == machineID {
			s.cfg.Machines = append(s.cfg.Machines[:i], s.cfg.Machines[i+1:]...)
			return s.saveLocked()
		}
	}
	return errors.New("未找到对应机器")
}

func (s *configStore) toggleCollapse(machineID string, collapsed bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.cfg.Machines {
		if s.cfg.Machines[i].ID == machineID {
			s.cfg.Machines[i].Collapsed = collapsed
			return s.saveLocked()
		}
	}
	return nil
}

func (s *configStore) addPresetFolder(machineID, name, folderPath string) (Machine, error) {
	p := cleanPresetPath(folderPath)
	if p == "" {
		return Machine{}, errors.New("目录路径不能为空")
	}
	displayName := strings.TrimSpace(name)
	if displayName == "" {
		return Machine{}, errors.New("目录显示名不能为空")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.cfg.Machines {
		if s.cfg.Machines[i].ID == machineID {
			for _, existing := range s.cfg.Machines[i].Folders {
				if existing.Path == p {
					return Machine{}, errors.New("该预设目录已存在")
				}
			}
			s.cfg.Machines[i].Folders = append(s.cfg.Machines[i].Folders, PresetFolder{
				ID:   newID(),
				Name: displayName,
				Path: p,
			})
			s.cfg.Machines[i].Collapsed = false
			if err := s.saveLocked(); err != nil {
				return Machine{}, err
			}
			return cloneMachine(s.cfg.Machines[i]), nil
		}
	}
	return Machine{}, errors.New("未找到对应机器")
}

func (s *configStore) deletePresetFolder(machineID, folderID string) (Machine, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.cfg.Machines {
		if s.cfg.Machines[i].ID == machineID {
			folders := s.cfg.Machines[i].Folders
			if len(folders) <= 1 {
				return Machine{}, errors.New("每台机器至少需要保留一个预设目录")
			}
			for j, f := range folders {
				if f.ID == folderID {
					s.cfg.Machines[i].Folders = append(folders[:j], folders[j+1:]...)
					if err := s.saveLocked(); err != nil {
						return Machine{}, err
					}
					return cloneMachine(s.cfg.Machines[i]), nil
				}
			}
			return Machine{}, errors.New("未找到对应预设目录")
		}
	}
	return Machine{}, errors.New("未找到对应机器")
}

func normalizeProtocol(p Protocol) Protocol {
	switch strings.ToLower(strings.TrimSpace(string(p))) {
	case string(ProtocolFTPS):
		return ProtocolFTPS
	case string(ProtocolSFTP):
		return ProtocolSFTP
	default:
		return ProtocolFTP
	}
}

func defaultPort(p Protocol) int {
	if p == ProtocolSFTP {
		return 22
	}
	return 21
}

func cleanPresetPath(raw string) string {
	p := strings.TrimSpace(raw)
	if p == "" {
		return ""
	}
	p = strings.ReplaceAll(p, "\\", "/")
	if p == "~" || strings.HasPrefix(p, "~/") {
		rest := strings.TrimPrefix(p, "~")
		rest = strings.TrimPrefix(rest, "/")
		if rest == "" {
			return "~"
		}
		return "~/" + strings.TrimPrefix(path.Clean("/"+rest), "/")
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return path.Clean(p)
}

func folderDisplayName(rawPath, custom string) string {
	if c := strings.TrimSpace(custom); c != "" {
		return c
	}
	p := cleanPresetPath(rawPath)
	if p == "~" {
		return "用户目录 (~)"
	}
	if p == "/" {
		return "根目录 (/)"
	}
	base := path.Base(p)
	if base == "" || base == "." || base == "/" {
		return p
	}
	return base
}

func newID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func cloneMachine(m Machine) Machine {
	cp := m
	cp.Folders = append([]PresetFolder(nil), m.Folders...)
	return cp
}

func cloneConfig(c AppConfig) AppConfig {
	cp := c
	cp.Machines = make([]Machine, len(c.Machines))
	for i, m := range c.Machines {
		cp.Machines[i] = cloneMachine(m)
	}
	return cp
}
