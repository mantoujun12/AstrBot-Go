## English

### Security

- Reject forward-slash UNC and device paths when importing skill ZIP archives, preventing outbound SMB requests before validation.
- Validate knowledge base IDs before deleting their directories so a crafted ID cannot remove other instance data.
- Resolve the dashboard endpoint port only from a live instance process instead of falling back to the configured port, so stored dashboard credentials are never sent to an unrelated process listening on that port.
- Stop reusing the stored proxy password when the proxy endpoint changes during testing or saving.
- Redact credentials and query strings from proxy and mirror URLs in exported diagnostics bundles.
- Check that a folder path is inside the data directory before probing it, preventing outbound SMB requests from crafted UNC paths.
- Create temporary configuration files with owner-only permissions on Unix before writing and remove failed temporary files.
- Resolve taskkill through the absolute System32 path during force kill so planted binaries cannot be executed instead of the system tool.
- Validate reference chip URLs before opening to block unsafe link schemes.

### Fixed

- Fix deleting another conversation closing the currently open chat.
- WebUI dashboard archive downloads now fall back to the direct GitHub release URL when a GitHub proxy is configured.
- Preserve multiline persona greeting entries when saving the persona form without changing them.
- Discard stale instance data loads after the data management dialog is closed or reopened for another instance.
- Clean up the legacy chat target listener when the chat view unmounts early and ignore stale target responses that would overwrite a newer switch event.
- Fix legacy WebUI bundle downloads failing after 30 seconds on slow connections.
- Skip the scheduled auto-restart when the instance is manually stopped during the backoff delay.
- Fix runtime component downloads failing after 30 seconds on slow connections or while paused.
- Stop tool call duration timers after the tool call finishes.
- Persist legacy ChatUI drafts, model and provider selections, configuration profile selections, and preferences.
- Discard stale skill file responses so rapidly switching skills or files cannot overwrite the open editor with another file's content.
- Surface session rename failures instead of updating the title locally when the dashboard returns an error.

## 中文

### 安全

- 导入技能 ZIP 压缩包时拒绝正斜杠形式的 UNC 与设备路径，避免在校验前触发对外 SMB 请求。
- 删除知识库目录前校验知识库 id，防止构造的 id 删除其他实例数据。
- 仪表盘端口的解析仅取自运行中的实例进程，不再回退到配置的端口，避免将保存的仪表盘凭据发送到监听该端口的无关进程。
- 测试或保存代理时，若代理地址、端口或用户名发生变化，不再复用已保存的旧密码。
- 导出的诊断包会清除代理地址与镜像地址中的凭据和查询参数。
- 打开文件夹前先校验路径位于数据目录内，避免构造的 UNC 路径在探测时触发对外 SMB 请求。
- 在 Unix 上写入前即以仅所有者可访问的权限创建临时配置文件，并清理失败的临时文件。
- 强制结束进程时通过 System32 绝对路径调用 taskkill，避免执行被植入的二进制文件替代系统工具。
- 打开引用链接前校验链接地址，阻止不安全协议的链接执行。

### 修复

- 删除其他会话时不再关闭当前打开的对话。
- 配置 GitHub 代理时，WebUI 仪表盘压缩包下载在代理失败后会回退到 GitHub 直连地址。
- 修复编辑人格时未修改开场白直接保存会将多行开场白拆分为多条的问题。
- 关闭数据管理对话框或切换到其他实例后丢弃过期的数据加载，避免旧数据覆盖当前内容。
- 聊天视图提前卸载时清理旧版聊天目标监听，并忽略会覆盖新切换事件的过期目标响应。
- 修复旧版 WebUI 压缩包在慢速网络下下载 30 秒后中断的问题。
- 修复自动重启退避期间手动停止实例后，实例仍会被自动重启的问题。
- 修复运行组件下载在慢速网络或暂停超过 30 秒后失败的问题。
- 修复工具调用结束后计时器仍在运行的问题。
- 修复旧版 ChatUI 的草稿、模型与服务商选择、配置文件选择及偏好设置无法持久化的问题。
- 丢弃过期的技能文件读取响应，避免快速切换技能或文件时旧内容覆盖当前编辑器。
- 当仪表盘返回错误时提示重命名会话失败，不再在本地更新会话标题。
