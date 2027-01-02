## English

### Fixed

- Fix a Windows crash after repeated tray right-clicks.
- Fix file uploads in chat hanging indefinitely when the dashboard stops responding.
- Fix WebUI bundle downloads failing after 30 seconds on slow connections.
- Prevent unblurred window transparency and let users choose supported window materials in Appearance.
- Restore sidebar navigation highlighting with router-aware links.
- Fix a Windows crash when opening the tray panel after using the native menu.
- Fix tray panel hangs, icon alignment, borders, and taskbar visibility.
- Fix chat drafts and model/config preferences not being saved.
- Fix a crash when the manifest record stores null instances.
- Fix tool-call duration timers continuing to run after the tool has finished.
- Fix chat target switch events leaking or stale target overwriting after leaving chat window.
- Saving a persona without editing its greetings no longer splits multiline entries.
- Prevent data from another instance overwriting a reopened Manage Data dialog.
- Deleting a conversation no longer closes the currently open one.
- Add a direct GitHub fallback when downloading the WebUI bundle through a proxy.
- Re-checking for updates no longer discards the already downloaded update file.
- Fix an instance auto-restarting after an explicit stop that follows a crash.
- Cancelling a download now stops immediately without fallback retries.
- Prevent a crash when toggling instance discovery sources while config.json stores a null source map.
- Fix renaming a conversation showing success when the dashboard rejected it.
- Fix paused downloads repeatedly flashing a resuming state while paused.
- Prevent stale skill file responses from overwriting the editor for another skill or file.

### Security

- Validate chat search reference chip URLs before opening them to prevent unsafe links.
- Reject dashboard and chat requests for stopped instances instead of connecting to their configured port.
- Require HTTPS for AstrBot source archive downloads, rejecting plain HTTP URLs and redirects.
- Redact credentials from proxy and mirror URLs in exported diagnostics bundles.
- Validate knowledge base IDs before deleting knowledge base directories so crafted IDs cannot remove parent directories.
- Only reuse the stored proxy password when the proxy URL, port, and username are unchanged, preventing credential leaks when testing or saving a different proxy.
- Check folder containment lexically before resolving or opening folders so UNC paths cannot trigger outbound SMB connections.
- Abort downloads that exceed the expected or maximum allowed size instead of filling the disk.

## 中文

### 修复

- 修复 Windows 上重复右键托盘图标后应用崩溃的问题。
- 修复聊天中上传文件在仪表盘无响应时无限等待的问题。
- 修复网络较慢时 WebUI 安装包下载在 30 秒后失败的问题。
- 修复窗口透明却没有模糊的问题，并在外观设置中提供系统支持的窗口材质。
- 使用路由感知链接恢复侧边栏导航高亮。
- 修复 Windows 上从原生菜单打开托盘面板时的崩溃。
- 修复托盘面板卡死、图标对齐、边框和任务栏显示问题。
- 修复聊天草稿以及模型和配置档案选择未被保存的问题。
- 修复清单记录中的 instances 为 null 时应用崩溃的问题。
- 修复工具调用结束后计时器仍持续运行的问题。
- 修复离开聊天窗口后聊天目标切换事件泄漏或过期目标覆盖当前目标的问题。
- 修复未编辑开场白就保存人格时多行条目被拆分的问题。
- 防止其他实例的数据覆盖重新打开的“管理数据”对话框。
- 删除会话时不再关闭当前正在查看的会话。
- 修复通过代理下载 WebUI 包时缺少 GitHub 直连回退的问题。
- 重新检查更新不再丢弃已下载的更新文件。
- 修复实例崩溃后即使手动停止仍会自动重启的问题。
- 取消下载后立即停止，不再重试回退地址。
- 修复 config.json 中实例发现来源映射为 null 时切换来源导致崩溃的问题。
- 修复仪表盘拒绝重命名会话时仍显示成功的问题。
- 修复下载暂停后进度反复闪现继续下载状态的问题。
- 防止过期的技能文件响应覆盖其他技能或文件的编辑器内容。

### 安全

- 校验聊天搜索引用标签中的链接后再打开，防止不安全链接。
- 拒绝已停止实例的仪表盘和聊天请求，不再连接其配置端口。
- 下载 AstrBot 源代码压缩包时强制使用 HTTPS，拒绝明文 HTTP 地址与重定向。
- 导出诊断包时清除代理与镜像 URL 中的凭据。
- 删除知识库目录前校验知识库 ID，防止构造的 ID 删除上级目录。
- 仅在代理地址、端口和用户名均未变更时复用已保存的代理密码，防止测试或保存其他代理时泄露凭据。
- 在解析或打开文件夹前先用词法路径校验其是否位于数据目录内，防止 UNC 路径触发外部 SMB 连接。
- 下载超过预期或允许上限的大小时立即中止，避免占满磁盘。
