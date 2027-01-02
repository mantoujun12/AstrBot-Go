## English

### Security

- Resolve the dashboard endpoint port only from a live instance process instead of falling back to the configured port, so stored dashboard credentials are never sent to an unrelated process listening on that port.

## 中文

### 安全

- 仪表盘端口的解析仅取自运行中的实例进程，不再回退到配置的端口，避免将保存的仪表盘凭据发送到监听该端口的无关进程。
