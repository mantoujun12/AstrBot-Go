## English

### Security

- Reject forward-slash UNC and device paths when importing skill ZIP archives, preventing outbound SMB requests before validation.
- Validate knowledge base IDs before deleting their directories so a crafted ID cannot remove other instance data.
- Resolve taskkill through the absolute System32 path during force kill so planted binaries cannot be executed instead of the system tool.

## 中文

### 安全

- 导入技能 ZIP 压缩包时拒绝正斜杠形式的 UNC 与设备路径，避免在校验前触发对外 SMB 请求。
- 删除知识库目录前校验知识库 id，防止构造的 id 删除其他实例数据。
- 强制结束进程时通过 System32 绝对路径调用 taskkill，避免执行被植入的二进制文件替代系统工具。
