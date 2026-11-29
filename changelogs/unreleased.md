## English

## Added

- Added a view switcher to the tray panel that toggles between the instance list and a miniature overview.
- Added OS notifications for resource threshold alerts and unexpected instance exits/restarts, plus task, scheduled-job, and launcher-update completions while the main window is hidden or unfocused, with master and per-category toggles in Settings.

## Fixed

- Version and runtime-component downloads now fall back from proxy or mirror sources to the official source on failure, retry transient errors, and verify archive size and checksums before installation.
- Backend error and task messages now follow the app language instead of always appearing in Chinese.

## 中文

## 新增

- 托盘面板新增视图切换，可在实例列表与精简概览之间切换。
- 新增系统通知：资源超过阈值告警、实例意外退出与自动重启时立即通知，主窗口隐藏或未聚焦时通知任务、定时任务与启动器更新的完成结果，可在设置中按类别开关。

## 修复

- 版本与运行时组件下载现在在代理或镜像失败时回退到官方源、对瞬时错误进行重试，并在安装前校验压缩包大小与校验和。
- 后端错误与任务消息现在跟随应用语言显示，不再始终为中文。
