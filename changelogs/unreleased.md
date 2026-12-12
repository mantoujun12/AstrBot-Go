## English

### Changed

- Show the instance WebUI's central status as the active task's live step message (reusing Tasks view copy) instead of a loading spinner; the only remaining spinner is the toolbar one.

### Fixed

- Fix Windows build compatibility with `windows` 0.101 window handles.
- Fix SHA-256 digest formatting compatibility with `sha2` 0.11.
- Fix instance column settings not hiding the version and port values in the table's name cell.

<!-- coderabbit-ai-generated:v1 -->

<!-- coderabbit-ai-generated-section:v1:df49023ef31dbea5be78f7e3089a813aab85a4e8cd339d63e5eb75b0b04d3400 -->

### Security

- Restrict Unix Node.js wrappers to their owner to protect private npm registry settings.

<!-- /coderabbit-ai-generated:v1 -->

## 中文

### 变更

- 实例 WebUI 中央状态改为显示当前任务的实时步骤消息（复用任务界面文案），不再显示中央加载动画；加载动画仅保留地址栏左侧一个。

### 修复

- 修复 `windows` 0.101 窗口句柄类型不兼容导致的 Windows 构建失败。
- 修复 `sha2` 0.11 下 SHA-256 摘要格式化的兼容性问题。
- 修复实例列表的列设置未隐藏表格实例名称下的版本号和端口值。

<!-- coderabbit-ai-generated:v1 -->

<!-- coderabbit-ai-generated-section:v1:60d5e1a3e86cdd43f57b429c2f4b1efe54ed477aa002e2b073ed8fa071230d41 -->

### 安全

- 将 Unix 上 Node.js 包装脚本的访问权限限制为仅所有者可用，以保护私有 npm 软件源设置。

<!-- /coderabbit-ai-generated:v1 -->
