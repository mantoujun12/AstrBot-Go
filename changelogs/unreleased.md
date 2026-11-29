## English

### Fixed

- The chat island now shows a visible error when deleting or renaming a session fails.
- Instance plugin and skill uninstall, WebUI update cleanup, and version removal now report real failures instead of pretending success.

### Security

- Redact secrets, full user paths, and credential URLs from logs, broadcast log entries, and returned error messages.
- Restricted dashboard chat request redirects to the instance's own origin, and media downloads now enforce their size limit while the body streams.
- Hardened plugin and skill path validation, and added safety checks to version archive removal and instance process discovery.

## 中文

### 修复

- 聊天窗口删除或重命名会话失败时，现在会显示可见的错误提示。
- 实例插件与技能卸载、WebUI 更新清理和版本移除现在会报告真实失败，不再假装成功。

### 安全

- 在日志、广播日志条目与返回的错误信息中隐藏密钥、完整用户路径与含凭据的 URL。
- 仪表盘聊天请求的重定向仅限实例自身的源，媒体下载改为在流式读取时即强制执行大小限制。
- 强化插件与技能的路径校验，并为版本压缩包移除与实例进程发现增加安全检查。
