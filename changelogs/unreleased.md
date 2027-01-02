## English

### Security

- Reject forward-slash UNC and device paths when importing skill ZIP archives, preventing outbound SMB requests before validation.
- Validate knowledge base IDs before deleting their directories so a crafted ID cannot remove other instance data.
- Redact credentials and query strings from proxy and mirror URLs in exported diagnostics bundles.

### Fixed

- Fix deleting another conversation closing the currently open chat.

## 中文

### 安全

- 导入技能 ZIP 压缩包时拒绝正斜杠形式的 UNC 与设备路径，避免在校验前触发对外 SMB 请求。
- 删除知识库目录前校验知识库 id，防止构造的 id 删除其他实例数据。
- 导出的诊断包会清除代理地址与镜像地址中的凭据和查询参数。

### 修复

- 删除其他会话时不再关闭当前打开的对话。
