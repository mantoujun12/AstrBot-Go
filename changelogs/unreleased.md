## English

### Added

- Chat supports selecting or pasting image and file attachments up to 32 MiB.
- Chat sessions now restore and stream active runs after reopening or switching back to a conversation.

### Changed

- Long conversations skip unchanged Markdown updates and lazy-load message images.
- Instance status updates now use lightweight events without rescanning backups or components.
- Chat requests now preserve message parts, reply context, and streaming or reasoning preferences.
- Launcher pages now load on demand to reduce the initial frontend bundle.

### Fixed

- Message action buttons now send their callbacks and stream the resulting reply.
- Chat message copy and usage buttons now expose accessible names and tooltips.
- Scheduled task changes now report persistence failures without updating the in-memory schedule.
- The tray panel keeps the anchor captured when it opens, so changing its height no longer shifts it when the taskbar moves, hides, or restarts.

### Security

- Proxy passwords are write-only and no longer appear in application snapshots.

## 中文

### 新增

- 聊天支持选择或粘贴不超过 32 MiB 的图片与文件附件。
- 聊天会话在重新打开或切回对话后可恢复并继续接收进行中的运行。

### 变更

- 长会话会跳过未变化的 Markdown 更新，并延迟加载消息图片。
- 实例状态更新改用轻量事件，不再重复扫描备份与组件。
- 聊天请求现在会保留消息片段、回复上下文以及流式与推理偏好。
- 启动器页面改为按需加载，减少前端初始包体积。

### 修复

- 消息操作按钮现在会发送回调并流式显示生成的回复。
- 聊天消息的复制与用量按钮现在提供可访问名称和悬停提示。
- 计划任务写入磁盘失败时会明确报错，并保留原有任务状态。
- 托盘面板改为在打开时固定锚点，任务栏移动、隐藏或重启后调整尺寸不再发生位置偏移。

### 安全

- 代理密码改为只写，不再出现在应用快照中。
