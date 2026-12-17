# AGENTS.md

## Collaboration

- Stay professional and upbeat, and use emojis and honorifics sparingly.
- Lead with the conclusion, then provide the key evidence and any necessary follow-up actions. Avoid making users reread the process.
- When the user is only asking a question, do not call tools. If accessing local files or running commands is genuinely necessary, ask for the user's consent first.
- Apply the same principle to Git operations. Commit, push, create or modify a PR, or rewrite history only after the user explicitly requests it. For irreversible operations, explain the impact and obtain confirmation first.
- Read the relevant code and configuration before making changes, and follow the existing structure. Do not rewrite unrelated modules for a narrowly scoped request.
- The workspace may already contain changes from the user or other collaborators. Preserve them and build on top of them. Never revert, overwrite, or delete them without authorization.
- If an ambiguity would materially affect the result, state the assumption or ask the user first. When a safe validation is possible within the current scope, prefer performing it yourself.

## Project Overview

`astrbot-go` is a desktop application built with Go, Wails v3, Vue 3, and pnpm. It provides a fast way to manage AstrBot instances, including version downloads, data backups, and automated Python runtime configuration.

Reference links:

- [AstrBot upstream repository](https://github.com/AstrBotDevs/AstrBot)
- [Wails v3 documentation](https://v3.wails.io/)
- [Vuetify documentation](https://vuetifyjs.com)

## Branch Ownership and Version Flow

- `main` owns the active Wails v3 (Go) release line starting at `v1.0.0` (`v1.x.y`). Main-line releases are titled `v<version>` (for example `v1.0.0`), are marked GitHub Latest, and serve the standard `releases/latest/download/latest.json` and `windows-installers.json` updater manifests.
- `legacy` owns the archived Tauri 2 (Rust) maintenance line `v0.7.x`. The `origin/legacy` branch must be kept permanently: never delete, force-delete, prune, or rewrite it. Do not merge Wails changes into `legacy`, and do not release `v0.7.x` from `main`.
- Version bumps are created through the manual `.github/workflows/bump-version.yml` workflow (`version` and `target` inputs). It validates semver and the selected channel (`main`: `1.x.y`, `legacy`: `0.7.x`), updates every embedded version for that branch, promotes `changelogs/unreleased.md` to `changelogs/v<version>.md`, recreates the empty draft, and opens a release branch/commit pull request against the selected branch instead of pushing directly to protected branches. A legacy bump also runs `cargo check --locked` under `src-tauri` and validates `src-tauri/Cargo.lock`; do not edit the lockfile manually.
- The repository's Actions settings must allow GitHub Actions to create pull requests; the Bump Version workflow uses the scoped `GITHUB_TOKEN` to open release PRs.
- `main` version embeds: `package.json`, `build/config.yml`, `build/windows/info.json`, `build/windows/nsis/wails_tools.nsh`, `build/linux/nfpm/nfpm.yaml`, `build/darwin/Info.plist`, `build/windows/wails.exe.manifest`, `internal/launcher/updater/updater.go`, `internal/launcher/diagnostics/diagnostics.go`, `internal/launcher/dashboard/chat.go`, and `internal/launcher/net/client.go`.
- `legacy` version embeds: `package.json`, `src-tauri/Cargo.toml`, `src-tauri/tauri.conf.json`, and the `astrbot-go` package entry in `src-tauri/Cargo.lock`. The legacy updater endpoint in `src-tauri/tauri.conf.json` must point at the legacy channel manifest `https://github.com/mantoujun12/AstrBot-Go/releases/download/legacy-updater/legacy-latest.json`.
- Legacy releases use `.github/workflows/legacy-release.yml` (port it to the `legacy` branch and replace the old Tauri `auto-release.yml` there). They are titled `Legacy v<version>` (for example `Legacy v0.7.1`), publish `legacy-latest.json` to the version release and the rolling prerelease `legacy-updater` channel, never upload `latest.json`, and are never marked GitHub Latest so the main release remains at the standard latest URL.

Repository documentation layout:

- `README.md` (English) and `README_zh.md` (Simplified Chinese): keep both files synchronized when features, platform support, tech stack, commands, links, or licensing details change.
- `CONTRIBUTING.md`: bilingual contribution guide in a single file; English comes first (`## English`), followed by Simplified Chinese (`## 中文`), separated cleanly rather than mixed line-by-line.
- `CODE_OF_CONDUCT.md` (English) and `CODE_OF_CONDUCT_zh.md` (Simplified Chinese): community code of conduct in separate language files.

## Tech Stack

- Wails v3
- Go
- Vue 3
- TypeScript
- Vite
- pnpm
- Vuetify 4
- Chart.js (MIT)

## Directory Responsibilities

- `src/`: Vue frontend code, split by window: `main/` (launcher), `chatui/` (ported upstream chat island) and `tray/` (tray panel).
- `main.go`: Wails v3 application assembly, service registration, single-instance setup, and embedded frontend assets.
- `internal/launcher/`: Go backend domain packages for configuration, paths, downloads, archives, processes, backups, instances, components, notifications, updater, and platform-specific code guarded by Go build tags.
- `internal/launcher/service/`: Wails service wrappers exposed to the frontend. Register new services in `main.go` and regenerate bindings when signatures change.
- `build/`: Wails build configuration, platform Taskfiles, and packaging assets (Windows NSIS/MSI, Linux AppImage/deb, macOS app/DMG).
- `build/config.yml`: Wails build metadata, dev-mode configuration, and application identity.
- `scripts/`: Windows portable zip packaging script and version bump helper for the release workflow.

When extending functionality, separate pages, components, services, and state logic by responsibility. Do not put downloads, process management, backup and restore logic, or complex frontend IPC calls into `App.vue`.

## Development Commands

Use pnpm consistently. Do not mix npm or yarn, and do not edit `pnpm-lock.yaml` manually. CI currently uses pnpm 10; keep workflow pins consistent when changing it.

Install frontend dependencies and generate Wails bindings:

```
pnpm install
wails3 task common:generate:bindings
```

Common commands:

```
pnpm dev             # Start the Vite frontend development server
pnpm build           # Type-check and build the frontend
pnpm test            # Run frontend Vitest tests
pnpm preview         # Preview the frontend build
wails3 dev -config ./build/config.yml       # Start the Wails desktop development app
wails3 task build                           # Build the host desktop binary
wails3 task package                         # Build the host platform installer(s)
pnpm portable                              # Build and package the Windows portable zip
```

Run Go checks from the repository root:

```
gofmt -l $(git ls-files '*.go')
go vet ./...
go test -race ./...
go build ./...
```

`main.go` embeds `dist/` with `go:embed` and the frontend imports generated bindings, so run bindings generation and `pnpm build` before Go checks on a clean checkout.

`pnpm dev` cannot validate Wails services, generated bindings, or native capabilities. When desktop integration is involved, use `wails3 dev -config ./build/config.yml` or the appropriate Go checks.

### Dependency and Registry Notes

- The default registry on this machine (`~/.npmrc`) is the npmmirror mirror, which can lag behind npm by days for fresh releases. When `pnpm install` fails with `ERR_PNPM_MINIMUM_RELEASE_AGE_VIOLATION` ("version not present in registry manifest") or a 404 tarball, check the version on `registry.npmjs.org` first; if it is published there, install with `--registry=https://registry.npmjs.org/`.
- Never downgrade a dependency or hand-edit `pnpm-lock.yaml` to work around mirror lag. The version is usually fine; the mirror is behind.
- A failed pre-run install can corrupt `node_modules` (for example, prune `.bin`) even though the lockfile is fine. Restore it with an official-registry install before trusting any subsequent build result.

## Frontend Conventions

- Use the Vue 3 Composition API and prefer `<script setup lang="ts">`.
- Keep TypeScript in strict mode and do not introduce `any`. Validate external data before converting it into explicit domain types.
- Wrap generated Wails bindings from `src/bindings` and `@wailsio/runtime` calls in `src/main/services/`. Pages and components should depend only on clear business methods, parameter types, and return types.
- Async operations must handle loading, success, empty, and failure states. Prevent duplicate submissions, race conditions, and uncaught exceptions.
- Use Vuetify 4 components and its theme system for new interfaces. Reuse existing design tokens and interaction patterns, and do not casually introduce a second UI framework.
- Ensure keyboard access, visible focus states, readable contrast, and meaningful labels. Critical actions must remain reachable when the desktop window is resized.
- Do not output sensitive paths, tokens, user configuration, or complete command arguments to frontend logs or the console.
- **Do not add unnecessary literary copy or sentences to the WebUI.**
- **Minimize explanatory text, especially in UI titles.**

<!-- coderabbit-ai-generated:v1 -->

<!-- coderabbit-ai-generated-section:v1:37a8a1edf55db89b1e84d52b43ff0ffe03d1211551322c062961fba3aa83abb0 -->

### Shared UI and Styles

- Reuse the launcher primitives in `src/main/components/ui/`, the shared components in `src/main/components/common/`, and the chat primitives in `src/chatui/components/shared/`. When multiple features need the same UI, put its markup and styling in a shared component. Keep state, domain data, i18n and service calls with the feature; pass presentation data by props and use slots for feature actions.
- Keep styles used by one component scoped to that component. Use the existing theme tokens and Vuetify overrides for global defaults. Keep platform styles, styles for generated content, and styles that target teleported elements at their existing boundaries. When a shared stylesheet must stay global, load it at the original point in the cascade and keep selectors tied to the owning components.
- Before removing a selector, check static and dynamic class names, transitions and keyframes, generated Markdown and HTML, Vuetify output, and all window entry points. Remove unused classes and duplicate declarations when their use and cascade are understood.
- A style refactor must preserve DOM semantics, events, focus, keyboard behavior and computed appearance. Compare before and after screenshots of affected routes and states at the same viewport and theme. Check both light and dark themes, narrow windows and overlays where applicable, and disclose any native states the browser preview cannot verify.

### Vuetify Control Conventions

<!-- /coderabbit-ai-generated:v1 -->

Shared control styling lives in `src/main/styles/controls.css` and `src/main/scss/components/`. Do not patch the same problem locally in one component when it applies to every instance of a control.

- `v-switch` must set `inset`, `color="primary"`, and `hide-details`. The active track is painted by the `bg-primary` class added by `color="primary"`; omitting `color` leaves the neutral `surface-variant` track and makes the enabled state look disabled. Bind `:loading` and `:disabled` to the saving state. Use `density="compact"` in settings rows, filters, and toolbars; in forms and dialogs keep the density consistent with adjacent fields.
- Standard option groups (`v-radio`, `v-checkbox`) set `color="primary"` and `density="compact"` on each item. `v-radio-group` sets `hide-details`, plus `inline` when the options fit on one line.
- Settings, filter, and toolbar inputs (`v-text-field`, `v-select`, `v-textarea`, `v-color-input`) use `variant="outlined"`, `density="compact"`, and `hide-details`. Form fields in dialogs keep `variant="outlined"` and may show validation messages instead of `hide-details`. Disable the control while its value is saving.
- `v-btn` variants express hierarchy:
  - one primary action per view: `color="primary" variant="flat"`;
  - secondary actions: `color="primary" variant="tonal"`;
  - toolbar, row, and link-like actions: `variant="text"` (add `color="primary"` when emphasized);
  - neutral secondary actions: `variant="outlined"`;
  - destructive actions: `color="error"`; restart, install, and rollback actions: `color="warning"`.
  Use `size="small"` in tables, dialogs, and setting rows. Give icon-only buttons an `aria-label` and a tooltip.
- `v-btn-toggle` uses `mandatory`, `divided`, `density="compact"`, `variant="outlined"`, and `color="primary"`, with `size="small"` buttons inside.
- `v-chip` uses `size="x-small"` or `size="small"` with `variant="tonal"` and a semantic color; keep the default pill corners and do not add `label`. `v-alert` uses `variant="tonal"`, `density="comfortable"`, and the matching semantic `type`. `v-progress-linear` uses `color="primary"`, `height="5"`, and `rounded`.
- Use `SettingsItem` for settings rows and `PageHeader`'s actions slot for page-level actions. Let action groups wrap and stay reachable at narrow desktop widths. For any other Vuetify element, follow the closest existing usage in the repository instead of Vuetify defaults.
- Use the radius tokens (`--astrbot-radius-control`, `--astrbot-radius-card`, and the other tokens in `src/main/scss/_radius-tokens.scss`) instead of hardcoded radii.

### Vuetify Cascade and Stacking Conventions

Project styles in `src/main/scss/` and component `<style>` blocks are unlayered, so they always beat Vuetify's `@layer` rules. When overriding a Vuetify default, verify the selector wins twice: over Vuetify's layered rule and over any competing unlayered rule in this repository. Count specificity including `:not()` arguments; a lower-specificity "fix" rule placed next to a higher-specificity global rule never takes effect (this is how a `border-radius: 0` group fix silently failed against the global `.v-btn` radius rule).

- Vuetify pins many surface radii (card, menu content, dialog, snackbar, alert, button group) to its 4px root default. Map every surface to a radius token from `src/main/scss/_radius-tokens.scss` instead of accepting the default, and keep parent and child radii aligned: menu popups carry their radius on `.v-overlay__content` with `v-card`/`v-sheet`/`v-list` children inheriting it, and `v-select` also attaches the elevation class to the content element, so a mismatched child radius lets the elevation shadow's corners show behind the panel.
- `v-btn-toggle` / `v-btn-group` buttons must stay square and inherit only the container's outer corners. A per-button radius breaks the `divided`/`outlined` border joins and the container's rounded overflow clips the last button.
- Vuetify teleports overlays to `body` starting at z-index 2400, and `.v-application__wrap` (`backface-visibility: hidden`) as well as any `isolation: isolate` shell create stacking contexts. z-index only competes within its own stacking context, so verify the full ancestor chain before trusting a z-index value. Window chrome that must stay above the dialog scrim, such as the custom title bar with its window controls, must be teleported to `body` and use an opaque chrome background while a scrimmed overlay is active (`:has()` is available in WebView2).
- Layout animation is scoped: `v-main` has no transition by default (tab switching must not animate); only the sidebar expand/collapse enables a `v-main` padding transition via the `.layout-animating` class in `App.vue`.

## Go and Wails Conventions

- Implement filesystem, process, download, archive extraction, environment variable, and privileged system operations in Go under `internal/launcher`. Expose them to the frontend through Wails services registered in `main.go`; do not grant the frontend arbitrary shell or path capabilities.
- Wails service methods are the IPC contract. Keep parameter and return types stable, register services in `main.go`, and regenerate the TypeScript bindings in `src/bindings` when signatures change. Keep field naming, nullability, and error shapes consistent between the frontend and backend.
- Go errors should include enough diagnostic context and expose a predictable error contract (see `internal/launcher/apperr`). The frontend must translate them into user-friendly messages rather than swallowing failures.
- Do not block Wails service calls with long-running work. Use goroutines, background tasks, context cancellation, and streamed events for downloads, extraction, and installation, and provide cancellable or at least observable progress.
- Pass external process arguments as arrays. Never concatenate user input into a shell command. Explicitly handle the working directory, environment variables, and exit codes.
- Follow the principle of least privilege when adding Wails services, events, or platform capabilities. Grant only the permissions required by the current feature, and justify them in the same change.
- Handle platform differences in paths, file permissions, and process behavior explicitly with Go build tags (`*_windows.go`, `*_linux.go`, `*_other.go`) and `runtime.GOOS`. Avoid hardcoding Windows path separators in shared logic.
- On Windows, apply native window attributes explicitly (for example, `DwmSetWindowAttribute` in `window_theme_windows.go`) and log failures. Wails `application.Auto` selects the translucent system backdrop, but custom DWM attributes must be applied deliberately; gate Windows 11-only visuals by OS build checks rather than assuming support.

## Data and Security

- Deletion, overwrite, restore, rollback, and process termination are high-risk operations. The frontend must require explicit confirmation, and the backend must validate the target again rather than relying solely on UI safeguards.
- Canonicalize and validate instance paths, backup destinations, and extraction paths. Do not modify content outside the instance root, and specifically guard against path traversal and Zip Slip.
- Download version files into a staging directory. Validate their source, size, or hash before an atomic replacement, and preserve recoverable previous data if the operation fails.
- Backup and restore operations must retain version, timestamp, instance information, and a manifest. Prefer temporary files and atomic renames when writing critical configuration.
- Redact tokens, passwords, full user paths, and private configuration from logs. Diagnostics should identify problems without exposing sensitive content.
- When changing AstrBot data formats or runtime environments, account for interrupted operations and repeated execution. Until the first stable release, do not add compatibility or migration code for data written by earlier versions.

## Copy and Internationalization

- Chinese copy must use full-width punctuation: `，。：；？！（）“”`. Do not use an ASCII comma `,` instead of `，` or an ASCII colon `:` instead of `：` at Chinese sentence boundaries.
- English copy, code, and `en-US` locale files must use ASCII punctuation: `, . : ; ( )`.
- Russian copy uses native typography such as `«»` and `—`; Japanese copy uses full-width punctuation such as `、。：「」`.
- Only adjust punctuation in comments, docstrings, and string literals. Punctuation that is part of code syntax must not be changed.
- Keep locale keys synchronized across `zh-CN`, `en-US`, `ru-RU`, and `ja-JP` when adding, removing, or modifying entries. Do not leave visible copy that exists in only some languages.
- When writing bilingual Markdown documents in a single file (such as `CONTRIBUTING.md` and `changelogs/*.md`), present English first and Simplified Chinese second in separate top-level language sections (`## English` and `## 中文`) rather than mixing both languages in the same paragraph or list item.
- Do not mechanically replace punctuation in URLs, regular expressions, version numbers, format placeholders, or code snippets.

## Verification Requirements

- For frontend changes, run at least `pnpm build` to confirm that `vue-tsc` and the Vite build pass, plus `pnpm test` for frontend logic changes. Run `wails3 task common:generate:bindings` first when Go service signatures changed. If the run fails on the pnpm supply-chain pre-check instead of on TypeScript or Vite, rerun with `--registry=https://registry.npmjs.org/` and report the real tool result; the policy error is an environment issue, not a code failure.
- For Go or Wails changes, generate bindings and build the frontend first (`wails3 task common:generate:bindings`, `pnpm build`), then run at least `gofmt -l $(git ls-files '*.go')`, `go vet ./...`, `go test -race ./...`, and `go build ./...`.
- For UI interaction, Wails services, filesystem operations, or process behavior, document the relevant manual verification. Run `wails3 dev -config ./build/config.yml` for desktop integration testing when possible.
- If the repository has no configured frontend lint or test script, do not invent commands or claim that they were run.
- Report only the commands that were actually run and their results during verification. Clearly disclose checks that were not run, platform behavior that could not be reproduced, and any remaining risks.

### Testing Requirements

- Add tests only where a wrong result is hard to notice and expensive to undo: path validation, version comparison, backup manifests, error conversion, repeated execution, and security boundaries. The build, `go vet`, `go test`, and the manual checks above cover the rest.
- In normal cases, do not create extra tests or probes. Do not test code that already has equivalent coverage, repeat the same assertion per branch, test framework or library behavior, or add fixtures, helpers, and test-only hooks that exist for a single case.
- A bug fix needs a regression test only when the bug sits in the list above and no existing test reaches it. Otherwise verify the fix with the existing checks and say what was run.
- Do not write throwaway probe scripts, temporary debug commands, debug prints, or ad-hoc assertion runs to confirm a change. Read the code and run the existing commands instead.
- Reserve probes for extreme cases that code review and the normal checks cannot judge: concurrency, timing, external process or hardware behavior, or data loss that reproduces only under real load. Keep the probe minimal, delete it and its artifacts before handing off, and report what it proved.

## Changelog and Release

References:

- [Semantic Versioning](https://semver.org/)
- [Keep a Changelog](https://keepachangelog.com/)

- Follow the rules described in `changelogs/README.md`.
- During development, add user-facing changes to `changelogs/unreleased.md` in the same pull request, under `Added`, `Changed`, `Deprecated`, `Removed`, `Fixed`, and `Security` as applicable. Internal refactors, CI changes, and documentation-only changes may skip it.
- Keep each entry short and focused on the most important user-visible change. One pull request contributes exactly one logical entry (one English bullet and its matching Chinese bullet in the same section), not one entry per section. Do not split one pull request across multiple entries; when it spans several areas, choose the most user-visible change.
- Keep `changelogs/*.md` bilingual with `## English` first and `## 中文` second, and omit empty sections instead of leaving placeholder headings.
- Section headings use each language's own words: under `## English` keep the Keep a Changelog originals `Added`, `Changed`, `Deprecated`, `Removed`, `Fixed`, and `Security`; under `## 中文` use `新增`, `变更`, `弃用`, `移除`, `修复`, and `安全`. Do not reuse the English headings in the Chinese section.
- `changelogs/unreleased.md` is a working draft. Leave its entries unannotated during development; pull request links are added only in the version update pull request. It is not used as release notes until it is renamed.
- Versions follow [Semantic Versioning](https://semver.org/); changelog entries follow [Keep a Changelog](https://keepachangelog.com/).
- After a release, continue development and keep adding entries to `changelogs/unreleased.md`; do not bump the version until you are ready to release.
- When ready to release, dispatch `.github/workflows/bump-version.yml` with the release `version` and `target` (`main` or `legacy`), then review and merge the generated release pull request. The workflow validates semver and the channel (`main`: `1.x.y`, `legacy`: `0.7.x`), updates every embedded version listed under Branch Ownership and Version Flow, renames `changelogs/unreleased.md` to `changelogs/v<version>.md`, and recreates an empty `changelogs/unreleased.md` for the next cycle. A legacy bump runs `cargo check --locked` under `src-tauri` and validates `src-tauri/Cargo.lock`. The release workflows enforce that all embedded versions match the release version and that `changelogs/v<version>.md` exists with real entries.
- In that release pull request, annotate every entry with its source pull request number as a full Markdown link: `([#12](https://github.com/mantoujun12/AstrBot-Go/pull/12))` in English sections and `（[#12](https://github.com/mantoujun12/AstrBot-Go/pull/12)）` in Chinese sections. Both language versions of an entry must link to the same pull request.
- Do not backfill pull request links into historical version files such as `changelogs/v0.1.1.md`.
- Before merging, rebase the version update pull request onto the latest target branch (`main` or `legacy`) and move concurrent `unreleased.md` entries into the new draft so they stay in the next release cycle.
- Merge the version update pull request into `main`. `.github/workflows/auto-release.yml` only publishes main-line Wails v3 (`v1.x.y`) releases. It builds Windows x64/ARM64, Linux x64, and macOS Apple Silicon/Intel artifacts and publishes the GitHub Release titled `v<version>` (marked GitHub Latest) with Wails-signed `latest.json` and `windows-installers.json` updater manifests.
- Release signing requires repository secrets `WAILS_UPDATER_PRIVATE_KEY` and `WAILS_UPDATER_PUBLIC_KEY` (generate them with `wails3 updater genkey`; keep the private key out of the repository). The write-enabled publish job signs and verifies both manifests with `wails3 updater manifest` and `wails3 updater verify` before uploading them.
- The main workflow only publishes when the version is on the `v1.x.y` channel, all embedded versions match, `changelogs/v<version>.md` exists with real entries, and no GitHub Release exists for the tag. An existing tag without a release also skips and requires manual handling.
- Legacy releases merge the version update pull request into `legacy`. The ported `.github/workflows/legacy-release.yml` on the `legacy` branch gates the `v0.7.x` channel and all legacy embedded versions, builds the Tauri artifacts, publishes the changelog plus generated notes, uploads `legacy-latest.json` (never `latest.json`), and updates the `legacy-updater` channel without marking the release GitHub Latest. The main `v1.x.y` release remains at the standard GitHub Latest URL.

## Commit Conventions

Use Conventional Commits with English messages, and keep each commit focused on a single responsibility.

Allowed types:

- `feat:` New feature
- `fix:` Bug fix
- `refactor:` Refactoring that does not change external behavior
- `chore:` Build, dependency, configuration, or maintenance work
- `docs:` Documentation-only changes

Use branch names based on the change type: `feat/xxx`, `fix/xxx`, `refactor/xxx`, `chore/xxx`, or `docs/xxx`.

Each commit and PR must address one concern. Do not mix unrelated formatting, dependency upgrades, copy fixes, and feature changes. Unless the user explicitly requests it, do not run commit, amend, rebase, force push, or create a PR.

## Pull Requests

- Start the title with a Conventional Commit type: `feat:`, `fix:`, `refactor:`, `chore:`, or `docs:`.
- Explain the purpose, main changes, user-visible impact, and verification actually performed in the description.
- Include screenshots or recordings for UI changes. Document risks and rollback procedures for data, permission, download, backup, and process operations.
- Do not conceal incomplete work, untested platforms, or known issues. Keep the PR scoped and independently reviewable.
