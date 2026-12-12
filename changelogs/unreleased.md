<!-- coderabbit-ai-generated:v1 -->

<!-- coderabbit-ai-generated-section:v1:747c1124e672921b6ec127e97f1b374da0b0babf858bc6f6a5227d8b73bf38e8 -->

## English

### Changed

- Show the instance WebUI's central status as the active task's live step message (reusing Tasks view copy) instead of a loading spinner; the only remaining spinner is the toolbar one.

### Fixed

- Fix Windows build compatibility with `windows` 0.101 window handles.
- Fix SHA-256 digest formatting compatibility with `sha2` 0.11.
- Fix instance column settings not hiding the version and port values in the table's name cell.

### Security

- Prevent custom npm registry settings from being interpreted as commands in Windows Node.js wrappers.

## 中文

### 变更

- 实例 WebUI 中央状态改为显示当前任务的实时步骤消息（复用任务界面文案），不再显示中央加载动画；加载动画仅保留地址栏左侧一个。

### 修复

- 修复 `windows` 0.101 窗口句柄类型不兼容导致的 Windows 构建失败。
- 修复 `sha2` 0.11 下 SHA-256 摘要格式化的兼容性问题。
- 修复实例列表的列设置未隐藏表格实例名称下的版本号和端口值。

### 安全

- 防止 Windows 下的 Node.js 包装脚本将自定义 npm 镜像源设置解释为命令。


<!-- /coderabbit-ai-generated:v1 -->