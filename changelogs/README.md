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

When preparing a release, dispatch the manual **Bump Version** workflow on `main` with a semantic `version` on the `v0.7.x` line and `target: legacy`:

1. The workflow validates the `v0.7.x` channel, updates every embedded legacy version listed in `AGENTS.md`, runs `cargo check` under `src-tauri` and validates `src-tauri/Cargo.lock` after every legacy bump, renames `unreleased.md` to `v<version>.md`, recreates an empty draft, and opens a release PR against `legacy`. Do not edit `pnpm-lock.yaml` or `Cargo.lock` manually; the bump helper also keeps the legacy updater endpoint on the `legacy-updater` channel.
2. Add the full Markdown link to the source PR to every entry in the version file. Use parentheses for English entries, for example `([#8](https://github.com/mantoujun12/AstrBot-Go/pull/8))`, and full-width parentheses for Chinese entries, for example `（[#8](https://github.com/mantoujun12/AstrBot-Go/pull/8)）`. The English and Chinese entries for the same logical change must link to the same PR.
3. Before merging, rebase onto the latest `legacy` and make sure any concurrently added entries are moved back to the new `unreleased.md`; `v<version>.md` should contain only changes included in this release.
4. Merge into `legacy`. `.github/workflows/legacy-release.yml` validates every legacy version source, the legacy updater endpoint, and the version file, then builds Windows x64/ARM64, Linux x64, and macOS Apple Silicon/Intel artifacts and creates the GitHub Release titled `Legacy v<version>`. The version file forms the first part of the release notes; the workflow then appends GitHub's automatically generated changelog, including contributors and the Full Changelog link, separated by a divider.
5. Legacy releases are never marked GitHub Latest and never upload `latest.json`. The release carries `legacy-latest.json` (also published to the rolling prerelease `legacy-updater` channel at `https://github.com/mantoujun12/AstrBot-Go/releases/download/legacy-updater/legacy-latest.json`), so legacy updates never overwrite the main updater URL. If the tag exists but no Release does, the workflow skips the release and prompts for manual handling.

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

准备发版时，在 `main` 上手动运行 **Bump Version** 工作流，填写 `v0.7.x` 版本线的语义化 `version` 与 `target: legacy`：

1. 工作流会校验 `v0.7.x` 版本线，更新 `AGENTS.md` 列出的全部 Legacy 内嵌版本来源；每次 Legacy 版本更新后都会在 `src-tauri` 下运行 `cargo check` 并校验 `src-tauri/Cargo.lock`，随后将 `unreleased.md` 重命名为 `v<版本号>.md`，重建空草稿，并创建以 `legacy` 为基线的版本更新 PR。不要手动编辑 `pnpm-lock.yaml` 或 `Cargo.lock`；bump 辅助脚本还会使 Legacy 更新地址保持在 `legacy-updater` 通道上。
2. 为版本文件中的每条记录补上来源 PR 的完整 Markdown 链接：英文条目使用半角括号，例如 `([#8](https://github.com/mantoujun12/AstrBot-Go/pull/8))`；中文条目使用全角括号，例如 `（[#8](https://github.com/mantoujun12/AstrBot-Go/pull/8)）`。同一逻辑条目的英文和中文必须链接到同一个 PR。
3. 合并前先变基到最新 `legacy`，确认 `unreleased.md` 中并发新增的条目已移回新的 `unreleased.md`；`v<版本号>.md` 只保留本次发布的内容。
4. 合入 `legacy`。`.github/workflows/legacy-release.yml` 会校验全部 Legacy 版本来源、Legacy 更新地址与版本文件，然后构建 Windows x64/ARM64、Linux x64 与 macOS Apple Silicon/Intel 产物，并创建标题为 `Legacy v<版本号>` 的 GitHub Release。版本文件的内容会作为 GitHub Release 说明的第一部分，工作流随后附上 GitHub 自动生成的变更列表（包括贡献者和 Full Changelog 链接），两者以分隔线隔开。
5. Legacy 版本永远不会标记为 GitHub Latest，也不会发布 `latest.json`。Release 携带 `legacy-latest.json`（同时发布到滚动预发布通道 `legacy-updater`，地址为 `https://github.com/mantoujun12/AstrBot-Go/releases/download/legacy-updater/legacy-latest.json`），因此 Legacy 更新不会覆盖正式版更新地址。若 tag 已存在但没有 Release，工作流会跳过并提示人工处理。

发版前确认每个条目都简短且已标注来源 PR 编号；可通过 `git log --follow -- changelogs/unreleased.md` 追溯条目的来源 PR。

历史版本文件（例如 `v0.1.1.md`）不补写 PR 链接。

发版后继续开发，改动仍写入新的 `unreleased.md`，不需要立即改版本。
