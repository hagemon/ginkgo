<p align="center">
  <img src="assets/icon-ui.png" width="76" height="76" alt="Ginkgo" />
</p>

<h1 align="center">Ginkgo</h1>

<p align="center">
  一个基于 Go 和 <a href="https://github.com/egoist/mygo">MyGo</a> 的轻量级 FTP / FTPS / SFTP 客户端。
</p>

<p align="center">
  <a href="README.md">English</a> · 简体中文
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshot-dark.png" />
    <source media="(prefers-color-scheme: light)" srcset="docs/screenshot-light.png" />
    <img src="docs/screenshot-light.png" alt="Ginkgo 主界面" width="880" />
  </picture>
</p>

## 简介

Ginkgo 使用纯 Go 开发，界面由 MyGo 原生 GPU 渲染，不依赖 Electron 或内嵌浏览器。支持 macOS (arm64)、Windows (amd64) 和 Linux (amd64)，程序包约 **16 MB**（macOS DMG 约 5.7 MB）。

## 主要功能

- **常用机器与预设目录**：在可折叠侧边栏里保存常用 FTP、FTPS、SFTP 服务器，每台机器下可添加多个常用目录，点一下就能直达。
- **多目录同时在线**：每个预设目录维护独立连接，可同时连多个远端并随时切换，绿点标示在线状态。
- **双栏文件浏览**：左侧本地目录、右侧远端目录，支持路径输入自动补全、路径容错回退以及隐藏文件开关。
- **常用文件操作与预览**：支持拖拽上传和下载（同名文件弹窗确认）、本地文件复制到系统剪贴板、重命名、新建文件夹、删除确认、本地和远端原地打包 ZIP，以及双击预览远端文件（≤ 10 MB，macOS 原生 Quick Look / 系统默认程序打开，后续下载直接复用缓存）。
- **命令行（`gink`）**：可在设置页一键安装（Windows 下分别支持 PowerShell/CMD 与 WSL），支持 `gink .`、`gink . mini`、`gink . mini:~` 快速打开当前目录并直连指定机器或预设目录。
- **传输队列与更新**：传输时底部自动展开显示实时速率与进度，支持检查更新后一键更新并重启。
- **外观与语言**：支持跟随系统 / 浅色 / 深色主题，提供简体中文、繁體中文、English 界面，以及可切换的点阵风格应用图标。

## 快捷键

| 快捷键 | 功能 |
| --- | --- |
| `Cmd+B` / `Ctrl+B` | 显示 / 隐藏侧边栏 |
| `Cmd+Shift+G` / `Ctrl+Shift+G` | 编辑当前栏路径 |

## 从源码构建

需要 Go 环境（版本见 `go.mod`，`mygo` 工具已固定在依赖中）：

```bash
# 本地运行
go tool mygo run .

# 构建 macOS (arm64)、Windows (amd64) 与 Linux (amd64) 版本
go tool mygo build -platform darwin/arm64,windows/amd64,linux/amd64 -skip-installer
```

## 致谢

- 基于 [MyGo](https://github.com/egoist/mygo) 构建
- 界面布局参考了 [Kero](https://github.com/egoist/kero)
