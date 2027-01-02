## English

### Security

- Reject forward-slash UNC and device paths when importing skill ZIP archives, preventing outbound SMB requests before validation.

### Fixed

- Clean up the legacy chat target listener when the chat view unmounts early and ignore stale target responses that would overwrite a newer switch event.

## 中文

### 安全

- 导入技能 ZIP 压缩包时拒绝正斜杠形式的 UNC 与设备路径，避免在校验前触发对外 SMB 请求。

### 修复

- 聊天视图提前卸载时清理旧版聊天目标监听，并忽略会覆盖新切换事件的过期目标响应。
