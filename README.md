<div align="center">

![AstrBot-Logo-Simplified](https://github.com/user-attachments/assets/36fb04e4-cc75-4454-bd8b-049d11aa86f9)

# AstrBot Go

<!-- badge -->

<a href="https://github.com/mantoujun12/AstrBot-Go/releases/latest"><img alt="GitHub Release" src="https://img.shields.io/github/v/release/mantoujun12/AstrBot-Go?color=76bad9"></a>
<a href="https://app.codecov.io/github/mantoujun12/AstrBot-Go"><img alt="Codecov" src="https://img.shields.io/codecov/c/github/mantoujun12/AstrBot-Go?logo=codecov"></a>
<a href="https://app.circleci.com/projects/github/mantoujun12/AstrBot-Go"><img alt="CircleCI" src="https://img.shields.io/circleci/build/github/mantoujun12/AstrBot-Go?logo=circleci"></a>
<a href="https://tauri.app"><img alt="Tauri 2.13.0" src="https://img.shields.io/badge/Tauri-2.13.0-24C8D8?logo=tauri&logoColor=white"></a>
<a href="https://vuetifyjs.com"><img alt="Vuetify 4.4.0" src="https://img.shields.io/badge/Vuetify-4.4.0-1867C0?logo=vuetify"></a>

<!-- badge -->

Desktop Client for AstrBot built with Tauri and Vuetify

Discover, create, and manage instances, with practical features

English | [简体中文](./README_zh.md)

</div>

> [!IMPORTANT]
> This is an unofficial project and may be unstable. For a stable experience, please use [AstrBotDevs/astrbot-launcher](https://github.com/AstrBotDevs/astrbot-launcher).

> [!NOTE]
> The v0.7.x series is the final release line built on the Tauri (Rust) backend and is maintained on the `legacy` branch. After v0.7.x, the app migrates to a Go backend using the Wails framework on `main` (v1.x.y).
>
> Existing v0.7.0 installations cannot update automatically across the Wails manifest change. Manually install the [current Wails release](https://github.com/mantoujun12/AstrBot-Go/releases/latest) or [Legacy v0.7.1](https://github.com/mantoujun12/AstrBot-Go/releases/tag/v0.7.1).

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
| Linux | 🟡 Partial | x64, ARM64 | Requires WebKitGTK 4.1 and other [Tauri system dependencies](https://v2.tauri.app/start/prerequisites/#linux). Release builds currently ship x64 packages only. |
| macOS | 🟡 Partial | Intel, Apple Silicon | Window adaptation only; building requires Xcode and its Command Line Tools |

Platform-specific capabilities are adapted through Rust conditional compilation and Tauri build configuration. The tray panel is available on Windows and macOS; Linux falls back to a fixed tray menu with only Show and Quit because appindicators do not receive click events. `.github/workflows/legacy-release.yml` builds Windows x64, Windows ARM64, Linux x64, macOS Apple Silicon and macOS Intel in parallel and attaches every installer to the same release, so a tagged version ships every built installer at once; Windows releases additionally include a portable zip containing only the main executable. Legacy releases are titled `Legacy v<version>`, are never marked GitHub Latest, and publish `legacy-latest.json` to the version release and the rolling `legacy-updater` channel instead of `latest.json`. macOS builds are unsigned and unnotarized, so Gatekeeper blocks the first launch until the app is approved manually.

## Tech Stack

- Desktop framework: [Tauri 2](https://v2.tauri.app/)
- Frontend:
    - [Vue 3](https://vuejs.org/)
    - [Vuetify 4](https://vuetifyjs.com/)
    - [TypeScript](https://www.typescriptlang.org/)
    - Chat window UI ported from AstrBot's upstream dashboard ChatUI (MIT, CodedThemes); see `src/chatui/LICENSE`
- Build and package manager:
    - [Vite](https://vite.dev/)
    - [pnpm](https://pnpm.io/)
- Native backend: [Rust](https://www.rust-lang.org/)

## Prerequisites

- Node.js and pnpm
- Rust toolchain
- System dependencies required by Tauri; see [Tauri prerequisites](https://v2.tauri.app/start/prerequisites/)

## Local Development

```
pnpm install
pnpm tauri dev
```

Run `pnpm dev` when debugging the frontend only. For a full production build:

```
pnpm build
pnpm tauri build
```

On Windows, run `pnpm portable` to build and package a portable zip of the main executable.

## Links

- Project and technical docs:
    - [AstrBot](https://github.com/AstrBotDevs/AstrBot)
    - [Tauri Docs](https://v2.tauri.app/)
    - [Vue Docs](https://vuejs.org/guide/introduction.html)
    - [Vuetify Docs](https://vuetifyjs.com/)
- Development and build:
    - [Tauri Prerequisites](https://v2.tauri.app/start/prerequisites/)
    - [Vite Guide](https://vite.dev/guide/)
    - [Rust Installation Guide](https://www.rust-lang.org/tools/install)
    - [pnpm Docs](https://pnpm.io/)
- Upstream projects:
    - [AstrBot](https://github.com/AstrBotDevs/AstrBot)
    - [astrbot-launcher](https://github.com/AstrBotDevs/astrbot-launcher)

## License

This project is licensed under the [MIT License](./LICENSE).
