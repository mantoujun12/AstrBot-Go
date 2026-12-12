## English

### Changed

- Show the instance WebUI's central status as the active task's live step message (reusing Tasks view copy) instead of a loading spinner; the only remaining spinner is the toolbar one.
- Align the Extensions page with the upstream AstrBot dashboard: one shared target instance for plugins and skills, text sub-tabs with a shared search, market category chips with sort options, installed plugin cards with icon actions, and skills rendered as outlined rows with batch select-all.

### Fixed

- Fix Windows build compatibility with `windows` 0.101 window handles.
- Fix SHA-256 digest formatting compatibility with `sha2` 0.11.
- Fix instance column settings not hiding the version and port values in the table's name cell.
- Fix the instance and backup lists falling back to the stacked card layout at narrow window widths instead of staying tables.

### Security

- Send automatic dashboard sign-in tokens only to the local WebUI.
- Keep chat attachments and clipboard uploads bound to their original instance when switching instances.
- Prevent malformed HTML attributes in chat replies and reasoning from becoming inline event handlers.
- Prevent custom npm registry settings from being interpreted as commands in Windows Node.js wrappers.
- Prevent Windows data directory names from being interpreted as commands by the Node.js PowerShell wrappers.
- Restrict Unix Node.js wrappers to their owner to protect private npm registry settings.
- Mask initial dashboard passwords in instance logs and diagnostic bundles.
- Prevent a cleared proxy password from being reused if keychain deletion fails.
- Prevent instance discovery from launching an untrusted executable lookup tool.
- Restrict instance configuration file permissions on Unix when saving or copying configurations.
- Prevent dashboard chat from reusing a cached sign-in token after the dashboard address or credentials change.
- Verify the local dashboard connection on Windows before sending automatic sign-in credentials.
- Require HTTPS at every redirect hop when installing or updating plugins.
- Require HTTPS for runtime downloads, including mirrors and redirects.
- Bound skill metadata reads when listing skills so a large SKILL.md body or header cannot exhaust launcher memory.
- Keep archive extraction inside its destination and prevent imported links from redirecting skill writes or instance cleanup.
- Strip special permission bits from files extracted from TAR and ZIP archives while preserving ordinary permissions.
- Limit archive expansion during imports, restores, and component installs.
- Reject oversized symbolic link targets during ZIP extraction to prevent excessive memory use.
- Limit decompression while reading backup metadata to protect the launcher from excessive memory use during backup discovery.
- Limit skill ZIP imports to 32 MiB per expanded entry and 128 MiB per archive.
- Limit the expanded size of plugin archives and metadata reads during installation and updates.
- Limit expanded ZIP and TAR file sizes and ZIP symlink targets to reduce disk and memory exhaustion during extraction.
- Limit tar.gz backup restore writes to preserve free disk space.

## 中文

### 变更

- 实例 WebUI 中央状态改为显示当前任务的实时步骤消息（复用任务界面文案），不再显示中央加载动画；加载动画仅保留地址栏左侧一个。
- 扩展页与上游 AstrBot 仪表盘对齐：插件与技能共用一个目标实例，文字子标签页搭配共享搜索框，插件市场提供分类标签与排序选项，已安装插件卡片改为图标操作，技能改为带全选的行式列表。

### 修复

- 修复 `windows` 0.101 窗口句柄类型不兼容导致的 Windows 构建失败。
- 修复 `sha2` 0.11 下 SHA-256 摘要格式化的兼容性问题。
- 修复实例列表的列设置未隐藏表格实例名称下的版本号和端口值。
- 修复实例与备份列表在窄窗口下回退为卡片布局，改为始终保持表格。

### 安全

- 仅向本机 WebUI 发送自动登录令牌。
- 切换实例时，聊天附件和剪贴板上传仅发送到原实例。
- 防止聊天回复和推理内容中的异常 HTML 属性被解析为内联事件处理程序。
- 防止 Windows 下的 Node.js 包装脚本将自定义 npm 镜像源设置解释为命令。
- 防止 Node.js PowerShell 包装脚本将 Windows 数据目录名称解释为命令。
- 将 Unix 上 Node.js 包装脚本的访问权限限制为仅所有者可用，以保护私有 npm 软件源设置。
- 在实例日志和诊断包中遮盖 WebUI 初始密码。
- 防止钥匙串删除失败时继续使用已清除的代理密码。
- 防止实例发现运行不可信的可执行文件查找工具。
- 在 Unix 上保存或复制实例配置时，限制配置文件的访问权限。
- 修复控制面板地址或凭据更改后，聊天仍可能复用旧登录令牌的问题。
- 在 Windows 上发送自动登录凭据前，验证本地仪表盘连接。
- 安装或更新插件时，要求每次重定向都使用 HTTPS。
- 运行组件下载必须使用 HTTPS，包括镜像和重定向。
- 列出技能时限制技能元数据的读取量，避免过大的 SKILL.md 正文或头部耗尽启动器内存。
- 将归档解压限制在目标目录内，防止导入的链接重定向技能写入或实例清理操作。
- 解压 TAR 和 ZIP 归档时移除文件的特殊权限位，同时保留普通权限。
- 限制导入、还原和安装组件时的归档解压大小。
- 解压 ZIP 时拒绝过长的符号链接目标，避免占用过多内存。
- 限制读取备份元数据时的解压量，防止启动器在扫描备份时占用过多内存。
- 导入技能 ZIP 时，解压后的单个条目最多为 32 MiB，整个压缩包最多为 128 MiB。
- 限制插件安装和更新时的解压大小及元数据读取大小。
- 限制 ZIP 和 TAR 文件的解压大小以及 ZIP 符号链接目标的长度，降低解压时耗尽磁盘空间或内存的风险。
- 限制还原 tar.gz 备份时写入的数据量，以保留可用磁盘空间。
