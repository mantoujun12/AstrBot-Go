## English

### Changed

- Show the instance WebUI's central status as the active task's live step message (reusing Tasks view copy) instead of a loading spinner; the only remaining spinner is the toolbar one.

### Fixed

- Fix Windows build compatibility with `windows` 0.101 window handles.
- Fix SHA-256 digest formatting compatibility with `sha2` 0.11.
- Fix instance column settings not hiding the version and port values in the table's name cell.

<!-- coderabbit-ai-generated:v1 -->

<!-- coderabbit-ai-generated-section:v1:5d944ecbf3cf288af6b61c2f1e52a65af971b9b8c6b9aadef0fe40e6bd6044db -->

### Security

- Strip special permission bits from files extracted from TAR and ZIP archives while preserving ordinary permissions.

<!-- /coderabbit-ai-generated:v1 -->

## 中文

### 变更

- 实例 WebUI 中央状态改为显示当前任务的实时步骤消息（复用任务界面文案），不再显示中央加载动画；加载动画仅保留地址栏左侧一个。

### 修复

- 修复 `windows` 0.101 窗口句柄类型不兼容导致的 Windows 构建失败。
- 修复 `sha2` 0.11 下 SHA-256 摘要格式化的兼容性问题。
- 修复实例列表的列设置未隐藏表格实例名称下的版本号和端口值。

<!-- coderabbit-ai-generated:v1 -->

<!-- coderabbit-ai-generated-section:v1:48c20d8a75d4568fdda4dc99caf9bea2b7f2e80aba3fb8b95f246d4a9c791fda -->

### 安全

- 解压 TAR 和 ZIP 归档时移除文件的特殊权限位，同时保留普通权限。

<!-- /coderabbit-ai-generated:v1 -->
