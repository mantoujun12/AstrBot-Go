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
- Add a direct GitHub fallback when downloading the WebUI bundle through a proxy.

### Security

- Validate chat search reference chip URLs before opening them to prevent unsafe links.
- Reject dashboard and chat requests for stopped instances instead of connecting to their configured port.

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
- 修复通过代理下载 WebUI 包时缺少 GitHub 直连回退的问题。

### 安全

- 校验聊天搜索引用标签中的链接后再打开，防止不安全链接。
- 拒绝已停止实例的仪表盘和聊天请求，不再连接其配置端口。
