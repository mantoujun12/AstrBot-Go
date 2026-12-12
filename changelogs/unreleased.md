<!-- coderabbit-ai-generated:v1 -->

<!-- coderabbit-ai-generated-section:v1:1bda13fa7e92a95445d33a078ec4b144c34b6f58830ce832d79a5a4e33f16c3d -->

## English

### Changed

- Show the instance WebUI's central status as the active task's live step message (reusing Tasks view copy) instead of a loading spinner; the only remaining spinner is the toolbar one.

### Fixed

- Fix Windows build compatibility with `windows` 0.101 window handles.
- Fix SHA-256 digest formatting compatibility with `sha2` 0.11.
- Fix instance column settings not hiding the version and port values in the table's name cell.

### Security

- Limit decompression while reading backup metadata to protect the launcher from excessive memory use during backup discovery.

## 中文

### 变更

- 实例 WebUI 中央状态改为显示当前任务的实时步骤消息（复用任务界面文案），不再显示中央加载动画；加载动画仅保留地址栏左侧一个。

### 修复

- 修复 `windows` 0.101 窗口句柄类型不兼容导致的 Windows 构建失败。
- 修复 `sha2` 0.11 下 SHA-256 摘要格式化的兼容性问题。
- 修复实例列表的列设置未隐藏表格实例名称下的版本号和端口值。

### 安全

- 限制读取备份元数据时的解压量，防止启动器在扫描备份时占用过多内存。

<!-- /coderabbit-ai-generated:v1 -->
