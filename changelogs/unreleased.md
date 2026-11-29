## English

## Added

- Added a view switcher to the tray panel that toggles between the instance list and a miniature overview.
- Added OS notifications for resource threshold alerts and unexpected instance exits/restarts, plus task, scheduled-job, and launcher-update completions while the main window is hidden or unfocused, with master and per-category toggles in Settings.
- Instance and launcher logs now persist to disk with size-based rotation, the Logs page shows history after a restart, startup failures include a recent log tail, and a redacted diagnostics bundle can be exported from the Logs page.
- Scheduled and manual backups can now stop a running instance, back it up, and restart it automatically, so always-on instances can be backed up on a schedule.
- Runtime components now surface available updates on the Versions page with a one-click update action, and a one-click acceleration toggle in Settings applies the recommended mirror set to all download sources.
- The tray menu and tray panel can now open the chat window directly, the tray icon shows a running-instance badge, portable builds keep their data next to the executable, and the chat window remembers its size and position.
- Added an opt-in experimental command palette (Ctrl+K) that jumps to pages, settings sections, and instance actions.

## Changed

- Settings → General options are now organized into grouped cards (startup & window, notifications, update checks, instance behavior, experimental).

## Fixed

- Version and runtime-component downloads now fall back from proxy or mirror sources to the official source on failure, retry transient errors, and verify archive size and checksums before installation.
- Backend error and task messages now follow the app language instead of always appearing in Chinese.

## Security

- Dashboard and proxy passwords are now stored in the OS keychain (Windows Credential Manager, macOS Keychain, or Linux Secret Service) instead of plaintext config files, and existing passwords are migrated automatically once.

## 中文

## 新增

- 托盘面板新增视图切换，可在实例列表与精简概览之间切换。
- 新增系统通知：资源超过阈值告警、实例意外退出与自动重启时立即通知，主窗口隐藏或未聚焦时通知任务、定时任务与启动器更新的完成结果，可在设置中按类别开关。
- 实例与启动器日志现在会持久化到磁盘并按大小轮转，日志页在重启后仍可查看历史记录，启动失败时附带最近的日志尾部，并可在日志页导出已脱敏的诊断包。
- 定时与手动备份现在可以自动停止运行中的实例、完成备份并重新启动，常驻实例也能按计划备份。
- 版本页现在会提示运行组件的可用更新并支持一键更新，设置中新增一键加速开关，可为所有下载源一键应用推荐镜像。
- 托盘菜单与托盘面板现在可以直接打开聊天窗口，托盘图标新增运行中实例角标，便携版现在将数据保存在可执行文件旁，聊天窗口会记住其大小与位置。
- 新增可选开启的实验性命令面板（Ctrl+K），可快速跳转页面、设置分区并执行实例操作。

## 变更

- 设置 → 常规中的选项现在按分组卡片组织（启动与窗口、通知、更新检查、实例行为、实验性）。

## 修复

- 版本与运行时组件下载现在在代理或镜像失败时回退到官方源、对瞬时错误进行重试，并在安装前校验压缩包大小与校验和。
- 后端错误与任务消息现在跟随应用语言显示，不再始终为中文。

## 安全

- 仪表盘与代理密码现在存储在系统钥匙串（Windows 凭据管理器、macOS 钥匙串或 Linux Secret Service）中，不再以明文保存在配置文件里，已有密码会自动完成一次性迁移。
