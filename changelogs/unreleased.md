## English

### Changed

- Show the instance WebUI's central status as the active task's live step message (reusing Tasks view copy) instead of a loading spinner; the only remaining spinner is the toolbar one.

### Fixed

- Fix Windows build compatibility with `windows` 0.101 window handles.
- Fix SHA-256 digest formatting compatibility with `sha2` 0.11.
- Fix instance column settings not hiding the version and port values in the table's name cell.

<!-- coderabbit-ai-generated:v1 -->

<!-- coderabbit-ai-generated-section:v1:24a3d35f2e1381de8218e03d99710f2042504320556a9f3e2d9196f133362abe -->

### Security

- Prevent dashboard chat from reusing a cached sign-in token after the dashboard address or credentials change.

<!-- /coderabbit-ai-generated:v1 -->

## 中文

### 变更

- 实例 WebUI 中央状态改为显示当前任务的实时步骤消息（复用任务界面文案），不再显示中央加载动画；加载动画仅保留地址栏左侧一个。

### 修复

- 修复 `windows` 0.101 窗口句柄类型不兼容导致的 Windows 构建失败。
- 修复 `sha2` 0.11 下 SHA-256 摘要格式化的兼容性问题。
- 修复实例列表的列设置未隐藏表格实例名称下的版本号和端口值。

<!-- coderabbit-ai-generated:v1 -->

<!-- coderabbit-ai-generated-section:v1:094a1e45c362efe27461bc9c50bb50c14e9ad12ca2052e758e6f0a7736890b53 -->

### 安全

- 修复控制面板地址或凭据更改后，聊天仍可能复用旧登录令牌的问题。

<!-- /coderabbit-ai-generated:v1 -->
