## English

### Changed

- Show the instance WebUI's central status as the active task's live step message (reusing Tasks view copy) instead of a loading spinner; the only remaining spinner is the toolbar one.

### Fixed

- Fix Windows build compatibility with `windows` 0.101 window handles.
- Fix SHA-256 digest formatting compatibility with `sha2` 0.11.
- Fix instance column settings not hiding the version and port values in the table's name cell.

<!-- coderabbit-ai-generated:v1 -->

<!-- coderabbit-ai-generated-section:v1:d34cc666a5d7b9beb5ca2e5fc3864098dd2c97c62e3f63f52a7b6664bb0e9ad8 -->

### Security

- Prevent skill metadata from exhausting launcher memory when listing local and plugin skills.

<!-- /coderabbit-ai-generated:v1 -->

## 中文

### 变更

- 实例 WebUI 中央状态改为显示当前任务的实时步骤消息（复用任务界面文案），不再显示中央加载动画；加载动画仅保留地址栏左侧一个。

### 修复

- 修复 `windows` 0.101 窗口句柄类型不兼容导致的 Windows 构建失败。
- 修复 `sha2` 0.11 下 SHA-256 摘要格式化的兼容性问题。
- 修复实例列表的列设置未隐藏表格实例名称下的版本号和端口值。

<!-- coderabbit-ai-generated:v1 -->

<!-- coderabbit-ai-generated-section:v1:ef7f3c992687fcd7d84f8ea4a6f575c71f20b47508d0e77378e174473881bd32 -->

### 安全

- 防止列出本地技能和插件技能时，技能元数据耗尽启动器内存。

<!-- /coderabbit-ai-generated:v1 -->
