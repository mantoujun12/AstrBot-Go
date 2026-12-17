## English

### Changed

- Move v0.7.x launcher updates to a dedicated legacy update channel; v0.7.0 users can manually install the [current Wails release](https://github.com/mantoujun12/AstrBot-Go/releases/latest) or [Legacy v0.7.1](https://github.com/mantoujun12/AstrBot-Go/releases/tag/v0.7.1) from the project and release pages.

### Security

- Update the `url` dependency to 2.5.9 to fix a stack overflow denial of service in URL origin parsing.
- Removed the optional Codecov bundle-analysis Vite plugin to eliminate a vulnerable transitive Zod dependency.

## 中文

### 变更

- v0.7.x 启动器更新改用独立的 legacy 更新通道；v0.7.0 用户可在项目页与发布页手动安装[当前 Wails 正式版](https://github.com/mantoujun12/AstrBot-Go/releases/latest)或 [Legacy v0.7.1](https://github.com/mantoujun12/AstrBot-Go/releases/tag/v0.7.1)。

### 安全

- 更新 `url` 依赖至 2.5.9，修复 URL 源解析中的栈溢出拒绝服务漏洞。
- 移除可选的 Codecov 打包分析 Vite 插件，以消除存在漏洞的传递依赖 Zod。
