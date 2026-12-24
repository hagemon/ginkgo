package ftpapp

// Protocol is the remote file transfer protocol supported by a machine.
type Protocol string

const (
	ProtocolFTP  Protocol = "ftp"
	ProtocolFTPS Protocol = "ftps"
	ProtocolSFTP Protocol = "sftp"
)

// PresetFolder is a saved directory bookmark under a machine.
type PresetFolder struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

// Machine represents a configured remote host in the sidebar.
type Machine struct {
	ID         string         `json:"id"`
	Alias      string         `json:"alias"`
	Protocol   Protocol       `json:"protocol"`
	Host       string         `json:"host"`
	Port       int            `json:"port"`
	Username   string         `json:"username"`
	Password   string         `json:"password,omitempty"`
	PrivateKey string         `json:"privateKey,omitempty"`
	Folders    []PresetFolder `json:"folders"`
	Collapsed  bool           `json:"collapsed"`
}

// AppConfig holds persisted user configuration.
type AppConfig struct {
	DefaultLocalDir string    `json:"defaultLocalDir"`
	SidebarWidth    int       `json:"sidebarWidth"`
	SidebarHidden   bool      `json:"sidebarHidden"`
	Theme           string    `json:"theme,omitempty"`
	Language        string    `json:"language,omitempty"`
	Icon            string    `json:"icon,omitempty"`
	CloseAction     string    `json:"closeAction,omitempty"`
	GitHubRepo      string    `json:"githubRepo,omitempty"`
	Machines        []Machine `json:"machines"`
}

// UpdateCheckResult describes the outcome of checking GitHub Releases.
type UpdateCheckResult struct {
	Checked        bool   `json:"checked"`
	IsLatest       bool   `json:"isLatest"`
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	HasUpdate      bool   `json:"hasUpdate"`
	ReleaseURL     string `json:"releaseUrl,omitempty"`
	AssetName      string `json:"assetName,omitempty"`
	DownloadURL    string `json:"downloadUrl,omitempty"`
	AssetSize      int64  `json:"assetSize,omitempty"`
	Error          string `json:"error,omitempty"`
	Message        string `json:"message"`
}

// FileEntry describes a file or directory on either the local or remote side.
type FileEntry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	IsDir   bool   `json:"isDir"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"modTime"`
	Mode    string `json:"mode,omitempty"`
}

// ListResult is the normalized listing of a directory.
type ListResult struct {
	Path          string      `json:"path"`
	Parent        string      `json:"parent"`
	Entries       []FileEntry `json:"entries"`
	HighlightPath string      `json:"highlightPath,omitempty"`
}

// ConnectionStatus describes the lifecycle state of a remote machine connection.
type ConnectionStatus string

const (
	StatusDisconnected ConnectionStatus = "disconnected"
	StatusConnecting   ConnectionStatus = "connecting"
	StatusConnected    ConnectionStatus = "connected"
	StatusLost         ConnectionStatus = "lost"
	StatusError        ConnectionStatus = "error"
)

// ConnectionState is the live state of a remote directory session.
type ConnectionState struct {
	SessionID   string           `json:"sessionId"`
	MachineID   string           `json:"machineId"`
	Status      ConnectionStatus `json:"status"`
	CurrentPath string           `json:"currentPath"`
	HomeDir     string           `json:"homeDir"`
	Error       string           `json:"error,omitempty"`
}

// ConnectResult returns both the connection state and the listed target folder.
type ConnectResult struct {
	Connection ConnectionState `json:"connection"`
	Listing    ListResult      `json:"listing"`
}

// TransferDirection indicates whether a transfer is an upload or download.
type TransferDirection string

const (
	TransferUpload   TransferDirection = "upload"
	TransferDownload TransferDirection = "download"
)

// TransferStatus indicates the state of a file transfer task.
type TransferStatus string

const (
	TransferQueued    TransferStatus = "queued"
	TransferRunning   TransferStatus = "running"
	TransferCompleted TransferStatus = "completed"
	TransferFailed    TransferStatus = "failed"
	TransferCanceled  TransferStatus = "canceled"
)

// TransferTask represents a single file upload or download job.
type TransferTask struct {
	ID           string            `json:"id"`
	Direction    TransferDirection `json:"direction"`
	SessionID    string            `json:"sessionId,omitempty"`
	MachineID    string            `json:"machineId"`
	MachineAlias string            `json:"machineAlias"`
	FileName     string            `json:"fileName"`
	SourcePath   string            `json:"sourcePath"`
	TargetPath   string            `json:"targetPath"`
	TotalBytes   int64             `json:"totalBytes"`
	Transferred  int64             `json:"transferred"`
	SpeedBps     float64           `json:"speedBps"`
	Percent      float64           `json:"percent"`
	Status       TransferStatus    `json:"status"`
	Error        string            `json:"error,omitempty"`
	StartedAt    int64             `json:"startedAt"`
	FinishedAt   int64             `json:"finishedAt,omitempty"`
}

// AddMachineRequest is the payload for creating a new remote machine.
type AddMachineRequest struct {
	Alias      string   `json:"alias"`
	Protocol   Protocol `json:"protocol"`
	Host       string   `json:"host"`
	Port       int      `json:"port"`
	Username   string   `json:"username"`
	Password   string   `json:"password"`
	PrivateKey string   `json:"privateKey"`
	DefaultDir string   `json:"defaultDir"`
	FolderName string   `json:"folderName"`
}

// UpdateMachineRequest updates an existing machine's connection details.
type UpdateMachineRequest struct {
	ID         string   `json:"id"`
	Alias      string   `json:"alias"`
	Protocol   Protocol `json:"protocol"`
	Host       string   `json:"host"`
	Port       int      `json:"port"`
	Username   string   `json:"username"`
	Password   string   `json:"password"`
	PrivateKey string   `json:"privateKey"`
}

// TestConnectionRequest tests connectivity without saving a machine.
type TestConnectionRequest struct {
	Protocol   Protocol `json:"protocol"`
	Host       string   `json:"host"`
	Port       int      `json:"port"`
	Username   string   `json:"username"`
	Password   string   `json:"password"`
	PrivateKey string   `json:"privateKey"`
	DefaultDir string   `json:"defaultDir"`
}

// AppBootstrap is the initial snapshot loaded when the frontend boots.
type AppBootstrap struct {
	OS          string            `json:"os"`
	HomeDir     string            `json:"homeDir"`
	PathSep     string            `json:"pathSep"`
	Config      AppConfig         `json:"config"`
	Connections []ConnectionState `json:"connections"`
	Transfers   []TransferTask    `json:"transfers"`
}
