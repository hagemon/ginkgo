# Changelog

## v0.3.4

### Improvements
- **Larger Windows Tray & Taskbar Icon**: Trimmed the outer macOS icon-grid transparent margin when rendering the Windows system tray and taskbar/window icons (both Default and Dot Matrix styles), making the icon fill its slot cleanly at native Windows scale without affecting macOS.

### Downloads
- **macOS (Apple Silicon)**: `ginkgo-0.3.4-macos-arm64.dmg`
- **Windows (x64)**: `ginkgo-0.3.4-windows-amd64.exe`
- **Linux (x64)**: `ginkgo-0.3.4-linux-amd64.zip`

## v0.3.3

### Fixes
- **Primary Button Loading Spinner Visibility**: Fixed the 3×3 pixel loading spinner appearing invisible inside accent-colored primary buttons (such as **Update Now** while downloading/installing an update, **Create** when zipping files, and **Reconnect** when restoring a dropped connection), which previously left a blank gap to the left of the button label. Accent primary buttons now render a high-contrast white pixel spinner with clearer disabled opacity in both light and dark themes.

### Downloads
- **macOS (Apple Silicon)**: `ginkgo-0.3.3-macos-arm64.dmg`
- **Windows (x64)**: `ginkgo-0.3.3-windows-amd64.exe`
- **Linux (x64)**: `ginkgo-0.3.3-linux-amd64.zip`

## v0.3.2

### Improvements
- **macOS Dock-Only Background Mode**: Removed the top menu bar tray icon on macOS—when **Minimize to Dock** is enabled in **Settings → General**, closing the window keeps Ginkgo running solely in the Dock (click the Dock icon to reopen, or right-click the Dock icon to open or quit). Windows and Linux continue to use the system tray icon as before.

### Downloads
- **macOS (Apple Silicon)**: `ginkgo-0.3.2-macos-arm64.dmg`
- **Windows (x64)**: `ginkgo-0.3.2-windows-amd64.exe`
- **Linux (x64)**: `ginkgo-0.3.2-linux-amd64.zip`

## v0.3.1

### What's New
- **Per-Session Local Directory Memory**: Opening a new remote session now inherits the current local folder and tracks its local path independently. Switching between connected (or reconnecting) remote sessions automatically restores each session's paired local directory, and disconnecting resets it cleanly for the next connection.
- **Reveal in File Manager**: Added **Reveal in File Manager** (`打开文件所在目录`) to the local pane context menu (for files, folders, and empty space) to jump straight to that location in Finder, Windows Explorer, or your Linux file manager.

### Downloads
- **macOS (Apple Silicon)**: `ginkgo-0.3.1-macos-arm64.dmg`
- **Windows (x64)**: `ginkgo-0.3.1-windows-amd64.exe`
- **Linux (x64)**: `ginkgo-0.3.1-linux-amd64.zip`

## v0.3.0

### What's New
- **Connection Health Check & Smart Reconnect**: Automatically probes active remote sessions every 10 seconds. When a connection drops, the sidebar status dot switches from green to red and the remote pane blurs with a **Reconnect** overlay that reconnects directly to your last visited directory rather than resetting to the sidebar preset folder.
- **Close Window to Tray**: Added **When closing window** (`Quit` / `Minimize to tray`, default `Quit`) in **Settings → General**, with a native system tray icon and context menu (**Open Ginkgo** / **Quit**).
- **File Path Navigation Highlight**: Entering an existing local or remote file path in the path bar jumps to its parent folder, highlights the file, and scrolls it into view.
- **Reveal from Transfer Queue**: Double-clicking a task in the transfer queue jumps to its destination folder and highlights the file (local pane for downloads, remote pane for uploads).

### Fixes
- **Transfer Cancellation**: Fixed clicking Cancel on an active upload or download appearing unresponsive—cancellation now immediately marks the task as canceled and aborts underlying FTP/FTPS sockets and SFTP file handles.

### Downloads
- **macOS (Apple Silicon)**: `ginkgo-0.3.0-macos-arm64.dmg`
- **Windows (x64)**: `ginkgo-0.3.0-windows-amd64.exe`
- **Linux (x64)**: `ginkgo-0.3.0-linux-amd64.zip`

## v0.2.3

### Fixes
- **Windows Console Flash**: Prevented background helper commands (`wsl.exe`, `powershell`) from flashing console windows when opening Settings, checking/installing CLI tools, or running self-updates (`CREATE_NO_WINDOW`).
- **WSL CLI Path Conversion & Encoding**: Separated `stdout` and `stderr` when invoking `wsl.exe` so Windows NAT proxy warnings on `stderr` (UTF-16LE) no longer corrupt UTF-8 Linux paths from `wslpath -u`, normalized `\\?\` prefixes with `/mnt/<drive>` fallback, and cleaned UTF-16LE BOM/NUL characters from WSL distro detection.
- **WSL CLI Uninstall**: Fixed `$HOME` expansion when uninstalling `~/.local/bin/gink` inside WSL.

### Downloads
- **macOS (Apple Silicon)**: `ginkgo-0.2.3-macos-arm64.dmg`
- **Windows (x64)**: `ginkgo-0.2.3-windows-amd64.exe`
- **Linux (x64)**: `ginkgo-0.2.3-linux-amd64.zip`

## v0.2.2

### What's New
- **Dual-Pane Copy, Cut & Paste**: Added Copy, Cut (with dimmed visual state), and Paste to both local and remote context menus as well as `Cmd/Ctrl+C`, `Cmd/Ctrl+X`, and `Cmd/Ctrl+V` shortcuts—supporting same-pane duplication/move, cross-pane upload/download, and pasting files copied from Finder/Explorer.
- **Same-Pane Drag into Folders**: Files and folders can now be dragged directly into subfolders or `..` within the same pane (both local and remote) to move them.

### Fixes
- **Windows / Linux Window Controls**: Replaced the oversized native caption bar buttons that misaligned with the rounded card header with compact Kero-style minimize, maximize/restore, and close buttons cleanly aligned inside the title bar.
- **Hidden Document & Temp Files**: Extended hidden-file filtering across local, remote, and path autocomplete to hide Office lock files (`~$*`), temp files (`~*.tmp`), backup files (`*~`), and OS metadata files (`Thumbs.db`, `desktop.ini`, `$RECYCLE.BIN`) by default until **Show hidden files** is enabled.

### Downloads
- **macOS (Apple Silicon)**: `ginkgo-0.2.2-macos-arm64.dmg`
- **Windows (x64)**: `ginkgo-0.2.2-windows-amd64.exe`
- **Linux (x64)**: `ginkgo-0.2.2-linux-amd64.zip`

## v0.2.1

### Improvements
- Simplified the update row in **Settings → General**: when a newer release is detected, it switches directly to **New version vX.Y.Z** with a single **Update Now** button and a dismiss (`×`) button.

### Downloads
- **macOS (Apple Silicon)**: `ginkgo-0.2.1-macos-arm64.dmg`
- **Windows (x64)**: `ginkgo-0.2.1-windows-amd64.exe`
- **Linux (x64)**: `ginkgo-0.2.1-linux-amd64.zip`

## v0.2.0

### What's New
- **`gink` CLI & Settings Installer**: Open local/WSL directories and connect saved hosts straight from the terminal (`gink .`, `gink . mini`, `gink . mini:~`), with interactive arrow-key IP selection when multiple machines share an alias. Installable from **Settings → CLI** (separate PowerShell/CMD and WSL options on Windows).
- **Remote File Preview**: Double-click (or right-click → Preview) remote files up to 10 MB to preview them in a clean native macOS Quick Look window or OS default app, with an inline loading spinner on the file row. Cached preview files are reused directly if you download the file later and cleaned up automatically when Ginkgo exits.
- **In-App Update & Restart**: Checks the latest GitHub Release with SemVer comparison and supports one-click **Update & Restart** (automatically refreshes installed CLI wrappers without forcing CLI installation).

### Downloads
- **macOS (Apple Silicon)**: `ginkgo-0.2.0-macos-arm64.dmg`
- **Windows (x64)**: `ginkgo-0.2.0-windows-amd64.exe`
- **Linux (x64)**: `ginkgo-0.2.0-linux-amd64.zip`

## v0.1.0

First release of Ginkgo — a lightweight pure-Go FTP / FTPS / SFTP desktop client built with MyGo.

### Highlights
- **Servers & Preset Folders**: Save frequently used FTP, FTPS, and SFTP hosts with preset directories in a collapsible sidebar (`Cmd/Ctrl+B`).
- **Multi-Session Support**: Connect to multiple remote directories simultaneously and switch freely without dropping sessions.
- **Dual-Pane Browser**: Local and remote panes with path editing (`Cmd/Ctrl+Shift+G`), folder autocomplete, hidden-file toggle, and virtualized scrolling.
- **File Operations**: Drag-and-drop upload/download with overwrite confirmation, copy local files to clipboard, rename, create folder, delete with confirmation, and in-place ZIP archiving (local & remote).
- **Transfer Queue & Settings**: Collapsible transfer panel with live speed and progress, System/Light/Dark themes, `简体中文` / `繁體中文` / `English` UI, and switchable Dot Matrix app icon.

### Downloads
- **macOS (Apple Silicon)**: `ginkgo-0.1.0-macos-arm64.dmg`
- **Windows (x64)**: `ginkgo-0.1.0-windows-amd64.exe`
- **Linux (x64)**: `ginkgo-0.1.0-linux-amd64.zip`
