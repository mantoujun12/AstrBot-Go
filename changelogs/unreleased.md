## English

### Changed

- Show the instance WebUI's central status as the active task's live step message (reusing Tasks view copy) instead of a loading spinner; the only remaining spinner is the toolbar one.
- Align the Extensions page with the upstream AstrBot dashboard: one shared target instance for plugins and skills, text sub-tabs with a shared search, market category chips with sort options, installed plugin cards with icon actions, and skills rendered as outlined rows with batch select-all.

### Fixed

- Fix Windows build compatibility with `windows` 0.101 window handles.
- Fix SHA-256 digest formatting compatibility with `sha2` 0.11.
- Fix instance column settings not hiding the version and port values in the table's name cell.
- Fix the instance and backup lists falling back to the stacked card layout at narrow window widths instead of staying tables.

## 中文

### 变更

- 实例 WebUI 中央状态改为显示当前任务的实时步骤消息（复用任务界面文案），不再显示中央加载动画；加载动画仅保留地址栏左侧一个。
- 扩展页与上游 AstrBot 仪表盘对齐：插件与技能共用一个目标实例，文字子标签页搭配共享搜索框，插件市场提供分类标签与排序选项，已安装插件卡片改为图标操作，技能改为带全选的行式列表。

### 修复

- 修复 `windows` 0.101 窗口句柄类型不兼容导致的 Windows 构建失败。
- 修复 `sha2` 0.11 下 SHA-256 摘要格式化的兼容性问题。
- 修复实例列表的列设置未隐藏表格实例名称下的版本号和端口值。
- 修复实例与备份列表在窄窗口下回退为卡片布局，改为始终保持表格。
