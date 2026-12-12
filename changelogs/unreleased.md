## English

### Changed

- Show the instance WebUI's central status as the active task's live step message (reusing Tasks view copy) instead of a loading spinner; the only remaining spinner is the toolbar one.

### Fixed

- Fix Windows build compatibility with `windows` 0.101 window handles.
- Fix SHA-256 digest formatting compatibility with `sha2` 0.11.
- Fix instance column settings not hiding the version and port values in the table's name cell.

<!-- coderabbit-ai-generated:v1 -->

<!-- coderabbit-ai-generated-section:v1:7b60680a220b9d2696d2eaa9e09741bd2962d33a8129939c89bd8984df07bbac -->

### Security

- Limit skill ZIP imports to 32 MiB per expanded entry and 128 MiB per archive.

## 中文

<!-- /coderabbit-ai-generated:v1 -->

### 变更

- 实例 WebUI 中央状态改为显示当前任务的实时步骤消息（复用任务界面文案），不再显示中央加载动画；加载动画仅保留地址栏左侧一个。

### 修复

- 修复 `windows` 0.101 窗口句柄类型不兼容导致的 Windows 构建失败。
- 修复 `sha2` 0.11 下 SHA-256 摘要格式化的兼容性问题。
<!-- coderabbit-ai-generated:v1 -->

<!-- coderabbit-ai-generated-section:v1:09ffa668daa8ae4242953f362b31721715e8128441f6c103df0be7c095a056b7 -->

- 修复实例列表的列设置未隐藏表格实例名称下的版本号和端口值。

### 安全

- 导入技能 ZIP 时，解压后的单个条目最多为 32 MiB，整个压缩包最多为 128 MiB。

<!-- /coderabbit-ai-generated:v1 -->
