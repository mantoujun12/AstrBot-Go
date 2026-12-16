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

基于 Wails v3、Go 与 Vuetify 构建的 AstrBot 桌面客户端

发现、创建、管理实例，并提供实用功能

[English](./README.md) | 简体中文

</div>

> [!IMPORTANT]
> 这是非官方项目，可能含有不稳定的风险。如需正常且稳定的使用，请转到 [AstrBotDevs/astrbot-launcher](https://github.com/AstrBotDevs/astrbot-launcher) 。

> [!NOTE]
> v0.7.x 系列是最后一个基于 Tauri（Rust）后端的版本线。当前开发已迁移到使用 Wails v3 的 Go 后端。

## 功能

- 管理多个 AstrBot 实例
- 发现外部部署的只读实例（Docker 容器、uv tool 安装、目录扫描）并打开其 WebUI
- 可搜索、筛选、排序实例，并在表格与卡片视图间切换；支持自定义显示列以及批量启动、重启或停止实例
- 下载并切换 AstrBot 版本
- 检查运行组件更新，并一键应用推荐下载镜像
- 备份与恢复实例数据；热备份可先停止运行中的实例、完成备份，再自动重新启动
- 自动配置 Python / Node.js / uv 运行环境
- 在托盘面板中查看实例状态，并在实例列表与精简概览之间切换，也可切换为原生托盘菜单
- 可从托盘直接打开聊天窗口，并在托盘图标上显示运行中实例角标
- 可按类别配置系统通知，用于资源告警、实例意外退出与后台任务完成提醒
- 持久化实例与启动器日志，重启后仍可查看，并可导出已脱敏的诊断包
- 在独立窗口中与实例聊天，支持图片与文件附件（Beta）
- 管理实例的人格、定时任务、MCP 服务器、配置文件与知识库
- 在扩展页管理插件与技能（Beta）
- 定时执行实例任务并查看执行历史
- 自动登录内嵌的 WebUI，并将仪表盘凭据安全存储在系统钥匙串中
- 使用实验性命令面板（`Ctrl+K`）快速跳转页面与设置，或执行实例操作

## 平台支持

| 平台 | 支持情况 | 支持架构 | 说明 |
| --- | --- | --- | --- |
| Windows | 🟢支持 | x64、ARM64 | 需要 WebView2；Windows ARM64 通过 x64 Python 运行环境兼容 |
| Linux | 🟡半支持 | x64、ARM64 | 需要 GTK4 与 WebKitGTK 6.0 开发包（例如 Debian/Ubuntu 上的 `libgtk-4-dev` 与 `libwebkitgtk-6.0-dev`）。发布构建目前仅提供 x64 的 AppImage 与 deb 安装包。 |
| macOS | 🟡半支持 | Intel、Apple Silicon | 仅窗口适配；运行需要 macOS 12 或更高版本，构建需要 Xcode 及其命令行工具 |

平台相关能力通过 `internal/launcher` 下的 Go 构建标签文件以及 Wails v3 的窗口、托盘与通知 API 实现。托盘面板在 Windows 与 macOS 上可用；Linux 使用原生托盘菜单而非面板窗口。`.github/workflows/auto-release.yml` 会并行构建 Windows x64、Windows ARM64、Linux x64、macOS Apple Silicon 与 macOS Intel，并把全部产物附加到同一个 Release：Windows 版包含 NSIS 安装程序、MSI、便携版 zip 以及用于便携更新的原始 exe；Linux 版包含 AppImage 与 deb；macOS 版包含 DMG 与更新用 app 压缩包。Release 还会发布由 Wails 签名的 `latest.json` 与 `windows-installers.json` 更新清单。macOS 构建不签名、不公证，首次启动会被 Gatekeeper 阻止，需要手动允许后才能打开。

## 技术栈

- 桌面框架：[Wails v3](https://v3.wails.io/)
- 原生后端：[Go](https://go.dev/)
- 前端：
    - [Vue 3](https://vuejs.org/)
    - [Vuetify 4](https://vuetifyjs.com/)
    - [TypeScript](https://www.typescriptlang.org/)
    - 聊天窗口界面移植自 AstrBot 上游仪表盘的 ChatUI（MIT，CodedThemes）；许可证见 `src/chatui/LICENSE`
- 构建与包管理：
    - [Vite](https://vite.dev/)
    - [pnpm](https://pnpm.io/)

## 开发环境

- Go（版本见 `go.mod`）与固定版本的 Wails v3 CLI：`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`
- Node.js 与 pnpm 10
- 平台依赖：
    - Windows：WebView2 运行时
    - Linux：GTK4 与 WebKitGTK 6.0 开发包（例如 `libgtk-4-dev` 与 `libwebkitgtk-6.0-dev`）
    - macOS：Xcode 及其命令行工具

## 本地开发

```
pnpm install
wails3 task common:generate:bindings
wails3 dev -config ./build/config.yml
```

`src/bindings` 为生成目录且已被 Git 忽略。修改 Go 服务签名后，或在运行 `pnpm dev`、`pnpm test`、`pnpm build` 等独立 pnpm 命令前，请先运行 `wails3 task common:generate:bindings`。

仅调试前端时可运行 `pnpm dev`。完整构建与打包使用：

```
pnpm build           # 对前端进行类型检查并构建
wails3 task build    # 构建当前平台的桌面可执行文件
wails3 task package  # 构建当前平台的安装包
```

Windows 上可运行 `pnpm portable` 构建并打包主程序 exe 的便携版 zip，或运行 `wails3 task windows:create:msi:installer` 构建每机器 MSI 安装包。

## 相关链接

- 项目与技术文档：
    - [AstrBot](https://github.com/AstrBotDevs/AstrBot)
    - [Wails v3 文档](https://v3.wails.io/)
    - [Vue 文档](https://vuejs.org/guide/introduction.html)
    - [Vuetify 文档](https://vuetifyjs.com/)
- 开发与构建：
    - [Wails v3 仓库](https://github.com/wailsapp/wails)
    - [Go 安装指南](https://go.dev/doc/install)
    - [Vite 文档](https://vite.dev/guide/)
    - [pnpm 文档](https://pnpm.io/)
- 上游项目：
    - [AstrBot](https://github.com/AstrBotDevs/AstrBot)
    - [astrbot-launcher](https://github.com/AstrBotDevs/astrbot-launcher)

## 许可证

本项目采用 [MIT License](./LICENSE)。
