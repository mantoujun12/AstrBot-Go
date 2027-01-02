## English

### Security

- Reject forward-slash UNC and device paths when importing skill ZIP archives, preventing outbound SMB requests before validation.
- Validate knowledge base IDs before deleting their directories so a crafted ID cannot remove other instance data.

### Fixed

- WebUI dashboard archive downloads now fall back to the direct GitHub release URL when a GitHub proxy is configured.

## 中文

### 安全

- 导入技能 ZIP 压缩包时拒绝正斜杠形式的 UNC 与设备路径，避免在校验前触发对外 SMB 请求。
- 删除知识库目录前校验知识库 id，防止构造的 id 删除其他实例数据。

### 修复

- 配置 GitHub 代理时，WebUI 仪表盘压缩包下载在代理失败后会回退到 GitHub 直连地址。
