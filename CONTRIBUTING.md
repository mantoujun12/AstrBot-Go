# Contributing

This document is written in English and Simplified Chinese. English comes first, and the two language sections are kept separate.

[English](#english) | [中文](#中文)

## English

Thank you for contributing to `astrbot-go`. Please read this guide and our [Code of Conduct](./CODE_OF_CONDUCT.md) before opening an issue or pull request.

### Prerequisites

- Go (see `go.mod`) and the pinned Wails v3 CLI: `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`
- Node.js and pnpm 10 (use `pnpm` consistently; do not mix `npm` or `yarn`, and do not edit `pnpm-lock.yaml` manually)
- Platform dependencies:
    - Windows: WebView2 Runtime
    - Linux: GTK4 and WebKitGTK 6.0 development packages (for example, `libgtk-4-dev` and `libwebkitgtk-6.0-dev` on Debian/Ubuntu)
    - macOS: Xcode and its Command Line Tools

### Local Development

Install dependencies, generate Wails bindings, and start the desktop app in development mode:

```bash
pnpm install
wails3 task common:generate:bindings
wails3 dev -config ./build/config.yml
```

Common commands:

```bash
pnpm dev             # Start the Vite frontend dev server only
pnpm build           # Run vue-tsc and build the frontend
pnpm test            # Run frontend Vitest tests
pnpm preview         # Preview the built frontend
wails3 dev -config ./build/config.yml  # Start the Wails desktop app in development mode
wails3 task build    # Build the host desktop binary
wails3 task package  # Build the host platform installer(s)
```

`src/bindings` is generated and gitignored. Regenerate it with `wails3 task common:generate:bindings` after changing Go service signatures or before running standalone pnpm commands. On Windows, `pnpm portable` packages the portable zip and `wails3 task windows:create:msi:installer` builds the per-machine MSI installer.

Backend checks:

```bash
gofmt -l $(git ls-files '*.go')
go vet ./...
go test -race ./...
go build ./...
```

`main.go` embeds `dist/` with `go:embed` and the frontend imports the generated bindings, so run the bindings generation and `pnpm build` before Go checks on a clean checkout.

### Project Structure

- `main.go`: Wails application assembly and service registration.
- `src/`: Vue 3 frontend (`<script setup lang="ts">`, Vuetify 4, strict TypeScript). Wrap generated Wails bindings from `src/bindings` and `@wailsio/runtime` calls in `src/main/services/` rather than placing process, download, or backup logic directly in `App.vue`.
- `internal/launcher/`: Go backend domain packages. Keep filesystem, process, archive, and environment operations in Go and expose them through Wails services; use Go build-tagged files for platform-specific behavior.
- `internal/launcher/service/`: Wails service wrappers exposed to the frontend. Register new services in `main.go` and regenerate the frontend bindings when signatures change.
- `build/`: Wails configuration, platform Taskfiles, and packaging assets (Windows NSIS/MSI, Linux AppImage/deb, macOS app/DMG).
- `changelogs/`: User-facing release notes and `unreleased.md` draft entries.

### Coding and Copy Conventions

- Keep TypeScript in strict mode and avoid `any`.
- Keep Wails service parameter and return types stable and consistent with the generated TypeScript bindings; translate backend errors into user-friendly messages in the frontend service layer.
- Validate paths and guard against path traversal, Zip Slip, and unintended writes outside the instance root.
- Do not log tokens, passwords, full user paths, or sensitive configuration.
- Keep locale keys synchronized across `zh-CN`, `en-US`, `ru-RU`, and `ja-JP` whenever user-facing copy changes.
- Use full-width punctuation in Chinese copy (`，。：；？！（）“”`), ASCII punctuation in English copy and code (`, . : ; ( )`), native Russian typography (`«»`, `—`), and full-width punctuation in Japanese (`、。：「」`).

### Branch and Commit Conventions

Name branches after the change type:

- `feat/xxx`
- `fix/xxx`
- `refactor/xxx`
- `chore/xxx`
- `docs/xxx`

Write commit messages and pull request titles in English using Conventional Commits:

- `feat:` new feature
- `fix:` bug fix
- `refactor:` refactoring without external behavior changes
- `chore:` build, dependency, configuration, or maintenance work
- `docs:` documentation-only changes

Keep each commit and pull request focused on a single concern.

### Verification Before Submitting

- Frontend changes: run `pnpm build` and `pnpm test`; run `wails3 task common:generate:bindings` first if Go service signatures changed.
- Go or Wails changes: run `gofmt -l $(git ls-files '*.go')`, `go vet ./...`, `go test -race ./...`, and `go build ./...` after generating bindings and building the frontend (`wails3 task common:generate:bindings`, `pnpm build`).
- Desktop interaction, process, backup, update, or download changes: verify with `wails3 dev -config ./build/config.yml` when possible and describe the manual test steps in the pull request.

### Changelog Rules

Follow [changelogs/README.md](./changelogs/README.md):

- Add user-facing changes to `changelogs/unreleased.md` in the same pull request. Internal refactors, CI changes, and documentation-only changes may skip it.
- Each pull request contributes at most one logical entry: one concise English bullet under `## English` and its matching Chinese bullet under `## 中文`, placed in the same section (`Added`, `Changed`, `Deprecated`, `Removed`, `Fixed`, or `Security`).
- Keep `changelogs/unreleased.md` unannotated during normal development; pull request links are added only in release pull requests.

### Pull Request Checklist

1. Create a scoped branch from `main`.
2. Complete the required frontend and Go/Wails verification commands.
3. Synchronize all locale files if UI text changed.
4. Update `changelogs/unreleased.md` if the change is user-visible.
5. Explain the purpose, main changes, user-visible impact, verification performed, and any remaining risks or rollback notes in the pull request description. Include screenshots or recordings for UI changes.

---

## 中文

感谢为 `astrbot-go` 做出贡献。在提交 Issue 或 Pull Request 前，请先阅读本指南以及[行为准则](./CODE_OF_CONDUCT_zh.md)。

### 环境要求

- Go（版本见 `go.mod`）与固定版本的 Wails v3 CLI：`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`
- Node.js 与 pnpm 10（统一使用 `pnpm`，不要混用 `npm` 或 `yarn`，也不要手动编辑 `pnpm-lock.yaml`）
- 平台依赖：
    - Windows：WebView2 运行时
    - Linux：GTK4 与 WebKitGTK 6.0 开发包（例如 Debian/Ubuntu 上的 `libgtk-4-dev` 与 `libwebkitgtk-6.0-dev`）
    - macOS：Xcode 及其命令行工具

### 本地开发

安装依赖、生成 Wails 绑定并启动桌面开发模式：

```bash
pnpm install
wails3 task common:generate:bindings
wails3 dev -config ./build/config.yml
```

常用命令：

```bash
pnpm dev             # 仅启动 Vite 前端开发服务器
pnpm build           # 运行 vue-tsc 类型检查并构建前端
pnpm test            # 运行前端 Vitest 测试
pnpm preview         # 预览前端构建产物
wails3 dev -config ./build/config.yml  # 启动 Wails 桌面端开发应用
wails3 task build    # 构建当前平台的桌面可执行文件
wails3 task package  # 构建当前平台的安装包
```

`src/bindings` 为生成目录且已被 Git 忽略。修改 Go 服务签名后，或在运行独立 pnpm 命令前，请使用 `wails3 task common:generate:bindings` 重新生成绑定。Windows 上可运行 `pnpm portable` 打包便携版 zip，或运行 `wails3 task windows:create:msi:installer` 构建每机器 MSI 安装包。

后端检查：

```bash
gofmt -l $(git ls-files '*.go')
go vet ./...
go test -race ./...
go build ./...
```

`main.go` 通过 `go:embed` 嵌入 `dist/`，且前端会导入生成的绑定，因此在干净检出上执行 Go 检查前，请先运行绑定生成与 `pnpm build`。

### 目录职责

- `main.go`：Wails 应用组装与服务注册。
- `src/`：Vue 3 前端代码（`<script setup lang="ts">`、Vuetify 4、TypeScript 严格模式）。应将 `src/bindings` 中的生成绑定与 `@wailsio/runtime` 调用封装在 `src/main/services/` 服务层，不要把下载、进程管理、备份恢复等逻辑直接塞进 `App.vue`。
- `internal/launcher/`：Go 后端领域包。文件系统、进程、压缩包解压和运行环境配置统一在 Go 层实现，并通过 Wails 服务暴露给前端；平台差异使用 Go 构建标签文件处理。
- `internal/launcher/service/`：暴露给前端的 Wails 服务封装。新增服务需在 `main.go` 中注册，签名变化后需重新生成前端绑定。
- `build/`：Wails 配置、各平台 Taskfile 以及打包资源（Windows NSIS/MSI、Linux AppImage/deb、macOS app/DMG）。
- `changelogs/`：面向用户的更新日志与 `unreleased.md` 待发布草稿。

### 代码与文案规范

- 保持 TypeScript 严格模式，不引入 `any`。
- 保持 Wails 服务参数与返回类型稳定，并与生成的 TypeScript 绑定一致；在前端服务层将后端错误转换为用户友好的提示。
- 校验并规范化实例路径、备份路径与解压目标路径，防止路径穿越、Zip Slip 以及越出实例根目录的写入。
- 禁止在日志或控制台中输出 Token、密码、完整用户路径和敏感配置。
- 新增、删除或修改界面文案时，必须同步更新 `zh-CN`、`en-US`、`ru-RU`、`ja-JP` 四个语言文件。
- 中文文案使用全角标点（`，。：；？！（）“”`），英文文案与代码使用 ASCII 标点（`, . : ; ( )`），俄文使用原生排版标点（`«»`、`—`），日文使用全角标点（`、。：「」`）。

### 分支与提交规范

分支名按改动类型命名：

- `feat/xxx`
- `fix/xxx`
- `refactor/xxx`
- `chore/xxx`
- `docs/xxx`

提交信息与 PR 标题统一使用英文 Conventional Commits：

- `feat:` 新功能
- `fix:` 问题修复
- `refactor:` 不改变外部行为的重构
- `chore:` 构建、依赖、配置或维护工作
- `docs:` 仅文档改动

每个提交和 PR 只聚焦单一职责，不要把无关格式化、依赖升级、文案调整和功能开发混在一起。

### 提交前验证

- 前端改动：至少运行 `pnpm build` 与 `pnpm test`；若修改了 Go 服务签名，请先运行 `wails3 task common:generate:bindings`。
- Go 或 Wails 改动：在生成绑定并构建前端（`wails3 task common:generate:bindings`、`pnpm build`）后，运行 `gofmt -l $(git ls-files '*.go')`、`go vet ./...`、`go test -race ./...` 和 `go build ./...`。
- 涉及桌面交互、进程行为、备份恢复、更新或下载流程的改动：尽可能通过 `wails3 dev -config ./build/config.yml` 完成桌面联调，并在 PR 中说明手动验证步骤。

### 变更日志规范

遵循 [changelogs/README.md](./changelogs/README.md)：

- 面向用户的改动需在同一个 PR 中写入 `changelogs/unreleased.md`；纯内部重构、CI 和仅文档改动可省略。
- 每个 PR 只写入一条逻辑记录：在 `## English` 与 `## 中文` 下的对应分节（`Added`/`新增`、`Changed`/`变更`、`Deprecated`/`弃用`、`Removed`/`移除`、`Fixed`/`修复`、`Security`/`安全`）各写一条简短记录，英文在前、中文在后，分节分开维护。
- 日常开发期间不在 `changelogs/unreleased.md` 中标注 PR 链接，PR 链接仅在发版 PR 中统一补齐。

### Pull Request 检查清单

1. 从 `main` 创建职责单一的分支。
2. 完成对应的前端与 Go/Wails 构建和静态检查。
3. 若修改了界面文案，确认四语种词条已同步。
4. 若包含用户可感知的变化，确认已更新 `changelogs/unreleased.md`。
5. 在 PR 描述中写明改动目的、主要变更、用户可见影响、实际执行过的验证命令以及风险或回滚说明；涉及 UI 变更时附上截图或录屏。
