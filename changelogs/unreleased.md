## English

### Security

- Reject forward-slash UNC and device paths when importing skill ZIP archives, preventing outbound SMB requests before validation.
- Validate knowledge base IDs before deleting their directories so a crafted ID cannot remove other instance data.
- Check that a folder path is inside the data directory before probing it, preventing outbound SMB requests from crafted UNC paths.

## 中文

### 安全

- 导入技能 ZIP 压缩包时拒绝正斜杠形式的 UNC 与设备路径，避免在校验前触发对外 SMB 请求。
- 删除知识库目录前校验知识库 id，防止构造的 id 删除其他实例数据。
- 打开文件夹前先校验路径位于数据目录内，避免构造的 UNC 路径在探测时触发对外 SMB 请求。
