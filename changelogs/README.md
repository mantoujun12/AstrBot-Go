# Changelog

## English

This directory records user-facing changes and provides release notes for the automated release workflow.

Versions follow [Semantic Versioning](https://semver.org/), and the changelog format is based on [Keep a Changelog](https://keepachangelog.com/).

### Unreleased

Each user-facing PR should produce one logical entry. In `unreleased.md`, choose the single most appropriate section—Added, Changed, Deprecated, Removed, Fixed, or Security—and write one English entry and its corresponding Chinese entry. Do not split a change into multiple entries or sections just because it covers multiple aspects. Purely internal refactoring, CI, and documentation changes may be omitted.

Section headings use each language's own words: under `## English`, keep the Keep a Changelog originals (`Added`, `Changed`, `Deprecated`, `Removed`, `Fixed`, `Security`); under `## 中文`, use `新增`, `变更`, `弃用`, `移除`, `修复`, `安全`.

Keep entries brief and describe only user-visible changes. Do not add empty sections.

`unreleased.md` is a working draft and is not used directly as release notes. Leave entries untagged during development; add PR links only in the release PR.

### Releasing

When preparing a release, dispatch the manual **Bump Version** workflow with a semantic `version` and a `target` (`main` or `legacy`):

1. The workflow validates the release channel, updates every embedded version listed in `AGENTS.md`, renames `unreleased.md` to `v<version>.md`, recreates an empty draft, and opens a release PR against the selected branch. For legacy, it also runs `cargo check --locked` under `src-tauri` to validate `Cargo.lock`. Do not edit `pnpm-lock.yaml` or `Cargo.lock` manually.
2. Add the full Markdown link to the source PR to every entry in the version file. Use parentheses for English entries, for example `([#8](https://github.com/mantoujun12/AstrBot-Go/pull/8))`, and full-width parentheses for Chinese entries, for example `（[#8](https://github.com/mantoujun12/AstrBot-Go/pull/8)）`. The English and Chinese entries for the same logical change must link to the same PR.
3. Before merging, rebase onto the latest target branch and move any concurrently added entries back to the new `unreleased.md`; `v<version>.md` should contain only changes included in this release.
4. Merge into `main` for a Wails release titled `v<version>`, or into `legacy` for a Tauri release titled `Legacy v<version>`. The corresponding release workflow validates all version files and the changelog before building Windows x64/ARM64, Linux x64, and macOS Apple Silicon/Intel artifacts.
5. Main releases are marked GitHub Latest and publish Wails-signed `latest.json` and `windows-installers.json`. Configure `WAILS_UPDATER_PRIVATE_KEY` and `WAILS_UPDATER_PUBLIC_KEY` first; the public key is embedded into builds and the private key is used only to sign manifests. Legacy releases are never Latest and publish `legacy-latest.json` through the rolling `legacy-updater` channel, so they do not overwrite the main updater URL.

Before releasing, ensure every entry is brief and includes its source PR number. Use `git log --follow -- changelogs/unreleased.md` to trace the source PR for an entry.

Do not add PR links to historical version files (for example, `v0.1.1.md`).

After releasing, continue development by adding changes to the new `unreleased.md`; there is no need to bump the version immediately.

---

## 中文

本目录记录面向用户的变更，并为自动发行工作流提供发布说明。

版本号遵循 [Semantic Versioning](https://semver.org/)，变更日志格式参考 [Keep a Changelog](https://keepachangelog.com/)。

### 待发布

每个面向用户的 PR 只产生一条逻辑条目：在 `unreleased.md` 的“新增”“变更”“弃用”“移除”“修复”“安全”中选择最合适的一个分节，写入一条英文条目和对应的中文条目。不要因为改动涉及多个方面就拆成多条，也不要分散到多个分节。纯内部重构、CI 和文档改动可以省略。

分节标题两种语言各用各的：`## English` 分节下使用 Keep a Changelog 原文的英文标题（`Added`、`Changed`、`Deprecated`、`Removed`、`Fixed`、`Security`）；`## 中文` 分节下使用中文标题（`新增`、`变更`、`弃用`、`移除`、`修复`、`安全`），不要沿用英文标题。

条目应简短，只描述用户可感知的变化。没有的分节（空分节）就不要添加。

`unreleased.md` 只是工作草稿，不会直接作为 Release 说明。开发期间条目保持不标注，PR 链接只在发版 PR 中补齐。

### 发版

准备发版时，手动运行 **Bump Version** 工作流并填写语义化 `version` 与 `target`（`main` 或 `legacy`）：

1. 工作流会校验版本线，更新 `AGENTS.md` 列出的全部内嵌版本来源，将 `unreleased.md` 重命名为 `v<版本号>.md`，重建空草稿，并创建以目标分支为基线的版本更新 PR。Legacy 版本还会在 `src-tauri` 下运行 `cargo check --locked` 来验证 `Cargo.lock`。不要手动编辑 `pnpm-lock.yaml` 或 `Cargo.lock`。
2. 为版本文件中的每条记录补上来源 PR 的完整 Markdown 链接：英文条目使用半角括号，例如 `([#8](https://github.com/mantoujun12/AstrBot-Go/pull/8))`；中文条目使用全角括号，例如 `（[#8](https://github.com/mantoujun12/AstrBot-Go/pull/8)）`。同一逻辑条目的英文和中文必须链接到同一个 PR。
3. 合并前先变基到最新目标分支，确认 `unreleased.md` 中并发新增的条目已移回新的 `unreleased.md`；`v<版本号>.md` 只保留本次发布的内容。
4. Wails 版本合入 `main`，Release 标题为 `v<版本号>`；Tauri Legacy 版本合入 `legacy`，标题为 `Legacy v<版本号>`。对应发布工作流会先校验全部版本来源与更新日志，再构建 Windows x64/ARM64、Linux x64 与 macOS Apple Silicon/Intel 产物。
5. 正式版会标记为 GitHub Latest，并发布由 Wails 签名的 `latest.json` 与 `windows-installers.json`。请预先配置 `WAILS_UPDATER_PRIVATE_KEY` 与 `WAILS_UPDATER_PUBLIC_KEY`；公钥嵌入构建产物，私钥仅用于发布时签署清单。Legacy 版本不会成为 Latest，而是通过滚动 `legacy-updater` 通道发布 `legacy-latest.json`，不会覆盖正式版更新地址。

发版前确认每个条目都简短且已标注来源 PR 编号；可通过 `git log --follow -- changelogs/unreleased.md` 追溯条目的来源 PR。

历史版本文件（例如 `v0.1.1.md`）不补写 PR 链接。

发版后继续开发，改动仍写入新的 `unreleased.md`，不需要立即改版本。
