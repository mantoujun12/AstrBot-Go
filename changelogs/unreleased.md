## English

### Security

- Reject forward-slash UNC and device paths when importing skill ZIP archives, preventing outbound SMB requests before validation.
- Validate knowledge base IDs before deleting their directories so a crafted ID cannot remove other instance data.
- Create temporary configuration files with owner-only permissions on Unix before writing and remove failed temporary files.

## 中文

### 安全

- 导入技能 ZIP 压缩包时拒绝正斜杠形式的 UNC 与设备路径，避免在校验前触发对外 SMB 请求。
- 删除知识库目录前校验知识库 id，防止构造的 id 删除其他实例数据。
- 在 Unix 上写入前即以仅所有者可访问的权限创建临时配置文件，并清理失败的临时文件。
