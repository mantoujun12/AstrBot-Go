## English

### Security

- Reject forward-slash UNC and device paths when importing skill ZIP archives, preventing outbound SMB requests before validation.
- Stop reusing the stored proxy password when the proxy endpoint changes during testing or saving.

## 中文

### 安全

- 导入技能 ZIP 压缩包时拒绝正斜杠形式的 UNC 与设备路径，避免在校验前触发对外 SMB 请求。
- 测试或保存代理时，若代理地址、端口或用户名发生变化，不再复用已保存的旧密码。
