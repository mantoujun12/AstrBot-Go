## English

### Security

- Reject forward-slash UNC and device paths when importing skill ZIP archives, preventing outbound SMB requests before validation.

### Fixed

- Discard stale instance data loads after the data management dialog is closed or reopened for another instance.

## 中文

### 安全

- 导入技能 ZIP 压缩包时拒绝正斜杠形式的 UNC 与设备路径，避免在校验前触发对外 SMB 请求。

### 修复

- 关闭数据管理对话框或切换到其他实例后丢弃过期的数据加载，避免旧数据覆盖当前内容。
