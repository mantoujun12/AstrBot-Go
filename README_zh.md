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

基于 Tauri 与 Vuetify 构建的 AstrBot 桌面客户端

发现、创建、管理实例，并提供实用功能

[English](./README.md) | 简体中文

</div>

> [!IMPORTANT]
> 这是非官方项目，可能含有不稳定的风险。如需正常且稳定的使用，请转到 [AstrBotDevs/astrbot-launcher](https://github.com/AstrBotDevs/astrbot-launcher) 。

> [!NOTE]
> v0.7.x 系列是最后一个基于 Tauri（Rust）后端的版本线，由 `legacy` 分支维护。v0.7.x 之后，应用将在 `main` 分支（v1.x.y）迁移到使用 Wails 框架的 Go 后端。
>
> 已安装的 v0.7.0 无法跨 Wails 清单变更自动更新。请手动安装[当前 Wails 正式版](https://github.com/mantoujun12/AstrBot-Go/releases/latest)或 [Legacy v0.7.1](https://github.com/mantoujun12/AstrBot-Go/releases/tag/v0.7.1)。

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
| Linux | 🟡半支持 | x64、ARM64 | 需要 WebKitGTK 4.1 等 [Tauri 系统依赖](https://v2.tauri.app/start/prerequisites/#linux)。发布构建目前仅提供 x64 安装包。 |
| macOS | 🟡半支持 | Intel、Apple Silicon | 仅窗口适配，构建时需要 Xcode 及其命令行工具 |

平台相关能力通过 Rust 条件编译和 Tauri 构建配置分别适配。托盘面板在 Windows 与 macOS 上可用；Linux 因 appindicator 不派发点击事件，会回退为仅含“显示”与“退出”的固定托盘菜单。`.github/workflows/legacy-release.yml` 会并行构建 Windows x64、Windows ARM64、Linux x64、macOS Apple Silicon 与 macOS Intel，并把全部安装包附加到同一个 Release，因此打上版本标签后会一并发布全部已构建的安装包；Windows 版 Release 还会额外附上一个仅含主程序 exe 的便携版 zip。Legacy 版本标题为 `Legacy v<版本号>`，永远不会标记为 GitHub Latest，而是把 `legacy-latest.json` 发布到对应版本 Release 与滚动通道 `legacy-updater`，不会使用 `latest.json`。macOS 构建不签名、不公证，首次启动会被 Gatekeeper 阻止，需要手动允许后才能打开。

## 技术栈

- 桌面框架：[Tauri 2](https://v2.tauri.app/)
- 前端：
    - [Vue 3](https://vuejs.org/)
    - [Vuetify 4](https://vuetifyjs.com/)
    - [TypeScript](https://www.typescriptlang.org/)
    - 聊天窗口界面移植自 AstrBot 上游仪表盘的 ChatUI（MIT，CodedThemes）；许可证见 `src/chatui/LICENSE`
- 构建与包管理：
    - [Vite](https://vite.dev/)
    - [pnpm](https://pnpm.io/)
- 原生后端：[Rust](https://www.rust-lang.org/)

## 开发环境

- Node.js 与 pnpm
- Rust 工具链
- Tauri 所需的系统依赖，参见 [Tauri prerequisites](https://v2.tauri.app/start/prerequisites/)

## 本地开发

```
pnpm install
pnpm tauri dev
```

仅调试前端时可运行 `pnpm dev`。完整构建使用：

```
pnpm build
pnpm tauri build
```

Windows 上可运行 `pnpm portable` 构建并打包主程序 exe 的便携版 zip。

## 相关链接

- 项目与技术文档：
    - [AstrBot](https://github.com/AstrBotDevs/AstrBot)
    - [Tauri 文档](https://v2.tauri.app/)
    - [Vue 文档](https://vuejs.org/guide/introduction.html)
    - [Vuetify 文档](https://vuetifyjs.com/)
- 开发与构建：
    - [Tauri 环境要求](https://v2.tauri.app/start/prerequisites/)
    - [Vite 文档](https://vite.dev/guide/)
    - [Rust 安装指南](https://www.rust-lang.org/tools/install)
    - [pnpm 文档](https://pnpm.io/)
- 上游项目：
    - [AstrBot](https://github.com/AstrBotDevs/AstrBot)
    - [astrbot-launcher](https://github.com/AstrBotDevs/astrbot-launcher)

## 许可证

本项目采用 [MIT License](./LICENSE)。
