<div align="center">

![AstrBot-Logo-Simplified](https://github.com/user-attachments/assets/36fb04e4-cc75-4454-bd8b-049d11aa86f9)

# AstrBot Go

<!-- badge -->

<a href="https://github.com/mantoujun12/AstrBot-Go/releases/latest"><img alt="GitHub Release" src="https://img.shields.io/github/v/release/mantoujun12/AstrBot-Go?color=76bad9"></a>
<a href="https://app.codecov.io/github/mantoujun12/AstrBot-Go"><img alt="Codecov" src="https://img.shields.io/codecov/c/github/mantoujun12/AstrBot-Go?logo=codecov"></a>
<a href="https://app.circleci.com/projects/github/mantoujun12/AstrBot-Go"><img alt="CircleCI" src="https://img.shields.io/circleci/build/github/mantoujun12/AstrBot-Go?logo=circleci"></a>
<a href="https://v3.wails.io/"><img alt="Wails v3.1.0" src="https://img.shields.io/badge/Wails-v3.1.0-DF0000"></a>
<a href="https://go.dev/"><img alt="Go 1.26.0" src="https://img.shields.io/badge/Go-1.26.0-00ADD8?logo=go&logoColor=white"></a>
<a href="https://vuetifyjs.com"><img alt="Vuetify 4.4.0" src="https://img.shields.io/badge/Vuetify-4.4.0-1867C0?logo=vuetify"></a>

<!-- badge -->

Desktop Client for AstrBot built with Wails v3, Go, and Vuetify

Discover, create, and manage instances, with practical features

English | [简体中文](./README_zh.md)

</div>

> [!IMPORTANT]
> This is an unofficial project and may be unstable. For a stable experience, please use [AstrBotDevs/astrbot-launcher](https://github.com/AstrBotDevs/astrbot-launcher).

> [!NOTE]
> The v0.7.x series was the last release line built on the Tauri (Rust) backend. Current development uses a Go backend with Wails v3.

## Features

- Manage multiple AstrBot instances
- Discover externally deployed read-only instances (Docker containers, `uv tool` installations, directory scan) and open their WebUI
- Search, filter, sort, and switch between table and card views for instances; customize visible columns and perform batch start, restart, or stop actions
- Download and switch AstrBot versions
- Check runtime component updates and apply recommended download mirrors with one click
- Back up and restore instance data, including hot backups that stop a running instance, back it up, and restart it automatically
- Automatically configure Python / Node.js / uv runtime environments
- Browse instance status and switch between the instance list and a compact overview from a tray panel, with an optional native tray menu
- Open chat directly from the tray and show running-instance badges on the tray icon
- Get configurable system notifications for resource alerts, unexpected instance exits, and background task completions
- Persist instance and launcher logs, browse them after restarts, and export redacted diagnostics bundles
- Chat with an instance in a standalone window, including image and file attachments (Beta)
- Manage instance personas, scheduled jobs, MCP servers, config files and knowledge bases
- Manage plugins and Skills from the Extensions page (Beta)
- Run instance tasks on a schedule and review the run history
- Sign in to the embedded WebUI automatically and store dashboard credentials securely in the OS keychain
- Use the experimental command palette (`Ctrl+K`) to jump to pages and settings or run instance actions

## Platform Support

| Platform | Support | Architectures | Notes |
| --- | --- | --- | --- |
| Windows | 🟢 Supported | x64, ARM64 | Requires WebView2; Windows ARM64 runs via an x64-compatible Python runtime |
| Linux | 🟡 Partial | x64, ARM64 | Requires GTK4 and WebKitGTK 6.0 development packages (for example, `libgtk-4-dev` and `libwebkitgtk-6.0-dev` on Debian/Ubuntu). Release builds currently ship x64 AppImage and deb packages only. |
| macOS | 🟡 Partial | Intel, Apple Silicon | Window adaptation only; requires macOS 12 or later, and building requires Xcode and its Command Line Tools |

Platform-specific capabilities are implemented in Go with build-tagged files under `internal/launcher` and Wails v3 window, tray, and notification APIs. The tray panel is available on Windows and macOS; Linux uses the native tray menu instead of the panel window. `.github/workflows/auto-release.yml` builds Windows x64, Windows ARM64, Linux x64, macOS Apple Silicon and macOS Intel in parallel and attaches every artifact to the same release: Windows releases include the NSIS installer, MSI, portable zip, and the raw executable used by portable updates; Linux includes the AppImage and deb; macOS includes the DMG and updater app archive. The release also publishes Wails-signed `latest.json` and `windows-installers.json` updater manifests. macOS builds are unsigned and unnotarized, so Gatekeeper blocks the first launch until the app is approved manually.

## Tech Stack

- Desktop framework: [Wails v3](https://v3.wails.io/)
- Native backend: [Go](https://go.dev/)
- Frontend:
    - [Vue 3](https://vuejs.org/)
    - [Vuetify 4](https://vuetifyjs.com/)
    - [TypeScript](https://www.typescriptlang.org/)
    - Chat window UI ported from AstrBot's upstream dashboard ChatUI (MIT, CodedThemes); see `src/chatui/LICENSE`
- Build and package manager:
    - [Vite](https://vite.dev/)
    - [pnpm](https://pnpm.io/)

## Prerequisites

- Go (see `go.mod`) and the pinned Wails v3 CLI: `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`
- Node.js and pnpm 10
- Platform dependencies:
    - Windows: WebView2 Runtime
    - Linux: GTK4 and WebKitGTK 6.0 development packages (for example, `libgtk-4-dev` and `libwebkitgtk-6.0-dev`)
    - macOS: Xcode and its Command Line Tools

## Local Development

```
pnpm install
wails3 task common:generate:bindings
wails3 dev -config ./build/config.yml
```

`src/bindings` is generated and gitignored. Run `wails3 task common:generate:bindings` after changing Go service signatures or before running standalone pnpm commands such as `pnpm dev`, `pnpm test`, or `pnpm build`.

Run `pnpm dev` when debugging the frontend only. For a full build and packaging:

```
pnpm build           # Type-check and build the frontend
wails3 task build    # Build the desktop binary for the host platform
wails3 task package  # Build the host platform installer(s)
```

On Windows, run `pnpm portable` to build and package a portable zip of the main executable, or run `wails3 task windows:create:msi:installer` to build the per-machine MSI installer.

## Links

- Project and technical docs:
    - [AstrBot](https://github.com/AstrBotDevs/AstrBot)
    - [Wails v3 Docs](https://v3.wails.io/)
    - [Vue Docs](https://vuejs.org/guide/introduction.html)
    - [Vuetify Docs](https://vuetifyjs.com/)
- Development and build:
    - [Wails v3 Repository](https://github.com/wailsapp/wails)
    - [Go Installation Guide](https://go.dev/doc/install)
    - [Vite Guide](https://vite.dev/guide/)
    - [pnpm Docs](https://pnpm.io/)
- Upstream projects:
    - [AstrBot](https://github.com/AstrBotDevs/AstrBot)
    - [astrbot-launcher](https://github.com/AstrBotDevs/astrbot-launcher)

## License

This project is licensed under the [MIT License](./LICENSE).
