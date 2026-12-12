## English

### Changed

- Show the instance WebUI's central status as the active task's live step message (reusing Tasks view copy) instead of a loading spinner; the only remaining spinner is the toolbar one.

### Fixed

- Fix Windows build compatibility with `windows` 0.101 window handles.
- Fix SHA-256 digest formatting compatibility with `sha2` 0.11.
- Fix instance column settings not hiding the version and port values in the table's name cell.

<!-- coderabbit-ai-generated:v1 -->

<!-- coderabbit-ai-generated-section:v1:7842ab2cb5562cf47350f0b9a11f830a002b3668d6217f46a32b52caeddcda4e -->

### Security

- Reject oversized symbolic link targets during ZIP extraction to prevent excessive memory use.

<!-- /coderabbit-ai-generated:v1 -->

## 中文

### 变更

- 实例 WebUI 中央状态改为显示当前任务的实时步骤消息（复用任务界面文案），不再显示中央加载动画；加载动画仅保留地址栏左侧一个。

### 修复

- 修复 `windows` 0.101 窗口句柄类型不兼容导致的 Windows 构建失败。
- 修复 `sha2` 0.11 下 SHA-256 摘要格式化的兼容性问题。
- 修复实例列表的列设置未隐藏表格实例名称下的版本号和端口值。

<!-- coderabbit-ai-generated:v1 -->

<!-- coderabbit-ai-generated-section:v1:eb60b4f576d9a30b42f9f3bca135fe12afdbca6cff41be2fc3e77f506b90af07 -->

### 安全

- 解压 ZIP 时拒绝过长的符号链接目标，避免占用过多内存。

<!-- /coderabbit-ai-generated:v1 -->
