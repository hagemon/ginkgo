<p align="center">
  <img src="assets/icon-ui.png" width="76" height="76" alt="Ginkgo" />
</p>

<h1 align="center">Ginkgo</h1>

<p align="center">
  A lightweight FTP / FTPS / SFTP desktop client built with Go and <a href="https://github.com/egoist/mygo">MyGo</a>.
</p>

<p align="center">
  English · <a href="README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshot-dark.png" />
    <source media="(prefers-color-scheme: light)" srcset="docs/screenshot-light.png" />
    <img src="docs/screenshot-light.png" alt="Ginkgo workspace" width="880" />
  </picture>
</p>

## Why Ginkgo

Ginkgo is written in pure Go with native GPU rendering via MyGo—no Electron, no bundled browser. The packaged binary is around **16 MB** (5.7 MB macOS DMG) and runs on macOS (Apple Silicon), Windows (amd64), and Linux (amd64).

## Features

- **Saved Servers & Preset Folders**: Group frequently used FTP, FTPS, and SFTP machines in a collapsible sidebar with preset directories under each host.
- **Multi-Session Connections**: Connect to multiple remote directories at the same time and switch between them without dropping active sessions.
- **Dual-Pane Browser**: Local files on the left, remote directory on the right, with path autocomplete, hidden-file toggle, and nearest-folder fallback when entering paths.
- **File Operations & Preview**: Drag-and-drop upload and download with overwrite prompts, copy local files to clipboard, rename, create folders, delete with confirmation, in-place ZIP archiving (local or remote), and double-click remote file preview (<= 10 MB, native macOS Quick Look / OS default app, reused on download).
- **CLI (`gink`)**: Installable from Settings (including PowerShell/CMD and WSL on Windows)—open any local/WSL directory (`gink .`) or jump directly to a saved server/folder (`gink . mini`, `gink . mini:~`).
- **Transfer Queue & Updates**: Collapsible bottom panel showing real-time speed and progress, plus in-app update check with one-click update & restart.
- **Customizable**: System / Light / Dark themes, Simplified Chinese / Traditional Chinese / English UI, and a switchable Dot Matrix app icon.

## Shortcuts

| Shortcut | Action |
| --- | --- |
| `Cmd+B` / `Ctrl+B` | Toggle sidebar |
| `Cmd+Shift+G` / `Ctrl+Shift+G` | Focus and edit path bar |

## Build from Source

Requires Go (see `go.mod`; the MyGo CLI is pinned as a Go tool).

```bash
# Run locally
go tool mygo run .

# Build for macOS (arm64), Windows (amd64), and Linux (amd64)
go tool mygo build -platform darwin/arm64,windows/amd64,linux/amd64 -skip-installer
```

## Credits

- Built with [MyGo](https://github.com/egoist/mygo)
- Layout and visual style inspired by [Kero](https://github.com/egoist/kero)
