use crate::config::{load_config, LanguagePreference};
use crate::process::InstanceState;
use crate::scheduler::ScheduledAction;
use crate::tasks::TaskKind;

#[derive(Debug, Clone, Copy, PartialEq, Eq, Default)]
pub(crate) enum Locale {
    #[default]
    ZhCn,
    EnUs,
    RuRu,
    JaJp,
}

impl Locale {
    pub(crate) fn from_tag(tag: &str) -> Option<Self> {
        let normalized = tag.trim().to_ascii_lowercase();
        if normalized.starts_with("zh") {
            Some(Self::ZhCn)
        } else if normalized.starts_with("en") {
            Some(Self::EnUs)
        } else if normalized.starts_with("ru") {
            Some(Self::RuRu)
        } else if normalized.starts_with("ja") {
            Some(Self::JaJp)
        } else {
            None
        }
    }

    pub(crate) fn detect() -> Self {
        sys_locale::get_locale()
            .as_deref()
            .and_then(Self::from_tag)
            .unwrap_or_default()
    }

    pub(crate) fn resolve(preference: LanguagePreference) -> Self {
        match preference {
            LanguagePreference::System => Self::detect(),
            LanguagePreference::ZhCn => Self::ZhCn,
            LanguagePreference::EnUs => Self::EnUs,
            LanguagePreference::RuRu => Self::RuRu,
            LanguagePreference::JaJp => Self::JaJp,
        }
    }

    pub(crate) fn tray_show(self) -> &'static str {
        match self {
            Self::ZhCn => "显示窗口",
            Self::EnUs => "Show Window",
            Self::RuRu => "Показать окно",
            Self::JaJp => "ウィンドウを表示",
        }
    }

    pub(crate) fn tray_quit(self) -> &'static str {
        match self {
            Self::ZhCn => "退出",
            Self::EnUs => "Quit",
            Self::RuRu => "Выход",
            Self::JaJp => "終了",
        }
    }

    pub(crate) fn tray_settings(self) -> &'static str {
        match self {
            Self::ZhCn => "打开设置",
            Self::EnUs => "Open Settings",
            Self::RuRu => "Открыть настройки",
            Self::JaJp => "設定を開く",
        }
    }

    pub(crate) fn tray_chat(self) -> &'static str {
        match self {
            Self::ZhCn => "打开聊天",
            Self::EnUs => "Open Chat",
            Self::RuRu => "Открыть чат",
            Self::JaJp => "チャットを開く",
        }
    }

    pub(crate) fn tray_open_webui(self) -> &'static str {
        match self {
            Self::ZhCn => "打开 WebUI",
            Self::EnUs => "Open WebUI",
            Self::RuRu => "Открыть WebUI",
            Self::JaJp => "WebUI を開く",
        }
    }

    pub(crate) fn tray_start(self) -> &'static str {
        match self {
            Self::ZhCn => "启动",
            Self::EnUs => "Start",
            Self::RuRu => "Запустить",
            Self::JaJp => "起動",
        }
    }

    pub(crate) fn tray_restart(self) -> &'static str {
        match self {
            Self::ZhCn => "重启",
            Self::EnUs => "Restart",
            Self::RuRu => "Перезапустить",
            Self::JaJp => "再起動",
        }
    }

    pub(crate) fn tray_no_instances(self) -> &'static str {
        match self {
            Self::ZhCn => "暂无实例",
            Self::EnUs => "No instances",
            Self::RuRu => "Нет экземпляров",
            Self::JaJp => "インスタンスなし",
        }
    }

    pub(crate) fn tray_instances(self, total: usize) -> String {
        match self {
            Self::ZhCn => format!("实例（{total}）"),
            Self::EnUs => format!("Instances ({total})"),
            Self::RuRu => format!("Экземпляры ({total})"),
            Self::JaJp => format!("インスタンス（{total}）"),
        }
    }

    pub(crate) fn tray_status(self, running: usize, total: usize) -> String {
        match self {
            Self::ZhCn => format!("{running} 个运行中 · 共 {total} 个实例"),
            Self::EnUs => format!("{running} running · {total} total"),
            Self::RuRu => format!("Работает: {running} · всего: {total}"),
            Self::JaJp => format!("{running} 個実行中 · 全 {total} 個"),
        }
    }

    pub(crate) fn instance_state(self, state: InstanceState) -> &'static str {
        match state {
            InstanceState::Running => match self {
                Self::ZhCn => "运行中",
                Self::EnUs => "Running",
                Self::RuRu => "Работает",
                Self::JaJp => "実行中",
            },
            InstanceState::Starting => match self {
                Self::ZhCn => "启动中",
                Self::EnUs => "Starting",
                Self::RuRu => "Запуск",
                Self::JaJp => "起動中",
            },
            InstanceState::Stopping => match self {
                Self::ZhCn => "停止中",
                Self::EnUs => "Stopping",
                Self::RuRu => "Остановка",
                Self::JaJp => "停止中",
            },
            InstanceState::Stopped => match self {
                Self::ZhCn => "已停止",
                Self::EnUs => "Stopped",
                Self::RuRu => "Остановлен",
                Self::JaJp => "停止済み",
            },
        }
    }

    pub(crate) fn tray_duration_less_minute(self) -> &'static str {
        match self {
            Self::ZhCn => "< 1 分",
            Self::EnUs => "< 1 min",
            Self::RuRu => "< 1 мин",
            Self::JaJp => "1 分未満",
        }
    }

    pub(crate) fn tray_duration_minutes(self, minutes: i64) -> String {
        match self {
            Self::ZhCn => format!("{minutes} 分"),
            Self::EnUs => format!("{minutes} min"),
            Self::RuRu => format!("{minutes} мин"),
            Self::JaJp => format!("{minutes} 分"),
        }
    }

    pub(crate) fn tray_duration_hours(self, hours: i64) -> String {
        match self {
            Self::ZhCn => format!("{hours} 小时"),
            Self::EnUs => format!("{hours} h"),
            Self::RuRu => format!("{hours} ч"),
            Self::JaJp => format!("{hours} 時間"),
        }
    }

    pub(crate) fn tray_duration_hours_minutes(self, hours: i64, minutes: i64) -> String {
        match self {
            Self::ZhCn => format!("{hours} 小时 {minutes} 分"),
            Self::EnUs => format!("{hours} h {minutes} min"),
            Self::RuRu => format!("{hours} ч {minutes} мин"),
            Self::JaJp => format!("{hours} 時間 {minutes} 分"),
        }
    }

    /// No dashboard login credentials are stored for the instance.
    pub(crate) fn dashboard_credentials_missing(self) -> String {
        match self {
            Self::ZhCn => "未配置 AstrBot 面板登录凭据，请在实例设置中填写用户名和密码。".to_string(),
            Self::EnUs => {
                "No AstrBot dashboard credentials are configured. Add the username and password in the instance settings."
                    .to_string()
            }
            Self::RuRu => {
                "Учётные данные панели AstrBot не заданы. Укажите имя пользователя и пароль в настройках экземпляра."
                    .to_string()
            }
            Self::JaJp => {
                "AstrBot ダッシュボードのログイン情報が未設定です。インスタンス設定でユーザー名とパスワードを入力してください。"
                    .to_string()
            }
        }
    }

    /// The dashboard rejected the stored username/password.
    pub(crate) fn dashboard_login_failed(self) -> String {
        match self {
            Self::ZhCn => "面板登录失败，请检查实例设置中的用户名和密码。".to_string(),
            Self::EnUs => {
                "Dashboard login failed. Check the username and password in the instance settings."
                    .to_string()
            }
            Self::RuRu => {
                "Не удалось войти в панель. Проверьте имя пользователя и пароль в настройках экземпляра."
                    .to_string()
            }
            Self::JaJp => {
                "ダッシュボードへのログインに失敗しました。インスタンス設定のユーザー名とパスワードを確認してください。"
                    .to_string()
            }
        }
    }

    /// Neither the desktop exchange nor stored credentials can produce a
    /// WebUI session; the embedded login form is the fallback.
    pub(crate) fn dashboard_webui_manual_login(self) -> String {
        match self {
            Self::ZhCn => {
                "免密登录不可用：请启动实例后在 WebUI 中手动登录，或在实例设置中填写面板用户名和密码。"
                    .to_string()
            }
            Self::EnUs => {
                "Passwordless sign-in is unavailable. Sign in manually in the WebUI, or configure the dashboard username and password in the instance settings."
                    .to_string()
            }
            Self::RuRu => {
                "Автоматический вход недоступен. Войдите в WebUI вручную или укажите имя пользователя и пароль панели в настройках экземпляра."
                    .to_string()
            }
            Self::JaJp => {
                "パスワードなしログインは利用できません。WebUI で手動ログインするか、インスタンス設定にダッシュボードのユーザー名とパスワードを入力してください。"
                    .to_string()
            }
        }
    }

    /// The account requires a TOTP code, which the launcher cannot supply.
    pub(crate) fn dashboard_mfa_unsupported(self) -> String {
        match self {
            Self::ZhCn => "该实例启用了两步验证（TOTP），暂不支持自动登录。".to_string(),
            Self::EnUs => {
                "This instance requires two-factor authentication (TOTP), which automatic login does not support yet."
                    .to_string()
            }
            Self::RuRu => {
                "На экземпляре включена двухфакторная аутентификация (TOTP); автоматический вход пока не поддерживается."
                    .to_string()
            }
            Self::JaJp => {
                "このインスタンスでは二段階認証（TOTP）が有効なため、自動ログインはまだ対応していません。"
                    .to_string()
            }
        }
    }

    /// The instance port could not be reached or the stream dropped.
    pub(crate) fn dashboard_unreachable(self) -> String {
        match self {
            Self::ZhCn => "与实例的连接中断，请确认实例已启动且端口可访问。".to_string(),
            Self::EnUs => "Lost connection to the instance. Make sure it is running and the port is accessible.".to_string(),
            Self::RuRu => "Соединение с экземпляром потеряно. Убедитесь, что он запущен и порт доступен.".to_string(),
            Self::JaJp => "インスタンスとの接続が切断されました。起動しているか、ポートがアクセス可能か確認してください。".to_string(),
        }
    }

    /// HTTP 404: the instance is too old for the dashboard chat API.
    pub(crate) fn dashboard_unsupported_version(self) -> String {
        match self {
            Self::ZhCn => "实例不支持该面板接口，请升级 AstrBot 后重试。".to_string(),
            Self::EnUs => {
                "The instance does not support this dashboard API. Update AstrBot and try again."
                    .to_string()
            }
            Self::RuRu => {
                "Экземпляр не поддерживает этот API панели. Обновите AstrBot и повторите попытку."
                    .to_string()
            }
            Self::JaJp => {
                "インスタンスはこのダッシュボード API に対応していません。AstrBot を更新してから再試行してください。"
                    .to_string()
            }
        }
    }

    /// HTTP 403: the account may not perform this request.
    pub(crate) fn dashboard_forbidden(self) -> String {
        match self {
            Self::ZhCn => "面板拒绝了该请求，请确认当前账号有权限访问。".to_string(),
            Self::EnUs => {
                "The dashboard rejected the request. Make sure the account is allowed to do this."
                    .to_string()
            }
            Self::RuRu => {
                "Панель отклонила запрос. Убедитесь, что у учётной записи есть нужные права."
                    .to_string()
            }
            Self::JaJp => {
                "ダッシュボードがリクエストを拒否しました。アカウントに権限があるか確認してください。"
                    .to_string()
            }
        }
    }

    /// Generic failure while processing a chat message.
    pub(crate) fn dashboard_stream_error(self) -> String {
        match self {
            Self::ZhCn => "AstrBot 处理消息失败。".to_string(),
            Self::EnUs => "AstrBot failed to process the message.".to_string(),
            Self::RuRu => "AstrBot не смог обработать сообщение.".to_string(),
            Self::JaJp => "AstrBot がメッセージを処理できませんでした。".to_string(),
        }
    }
}

/// Resolve the locale from the persisted app config, falling back to the
/// system locale (then Chinese) when the config cannot be read. Error paths
/// call this directly instead of threading a `Locale` through every layer.
pub(crate) fn current_locale() -> Locale {
    load_config()
        .map(|config| Locale::resolve(config.language_preference))
        .unwrap_or_default()
}

impl Locale {
    // === Download ============================================================

    /// A second download with the same id was requested.
    pub(crate) fn download_already_in_progress(self) -> &'static str {
        match self {
            Self::ZhCn => "该下载已在进行中",
            Self::EnUs => "This download is already in progress",
            Self::RuRu => "Эта загрузка уже выполняется",
            Self::JaJp => "このダウンロードはすでに実行中です",
        }
    }

    /// A pause/resume/cancel command found no active download.
    pub(crate) fn download_not_in_progress(self) -> &'static str {
        match self {
            Self::ZhCn => "没有正在进行的下载",
            Self::EnUs => "No download is in progress",
            Self::RuRu => "Нет активной загрузки",
            Self::JaJp => "実行中のダウンロードはありません",
        }
    }

    /// A version archive cannot be removed while its download is in flight.
    pub(crate) fn version_remove_download_active(self) -> &'static str {
        match self {
            Self::ZhCn => "该版本正在下载，无法移除。",
            Self::EnUs => "The version cannot be removed while its download is in progress.",
            Self::RuRu => "Версию нельзя удалить, пока идёт её загрузка.",
            Self::JaJp => "ダウンロード中のバージョンは削除できません。",
        }
    }

    /// The downloaded Zip archive failed structural validation.
    pub(crate) fn download_invalid_zip(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("下载的 Zip 压缩包无效或已损坏：{detail}"),
            Self::EnUs => {
                format!("The downloaded Zip archive is invalid or corrupted: {detail}")
            }
            Self::RuRu => {
                format!("Скачанный Zip-архив недействителен или повреждён: {detail}")
            }
            Self::JaJp => {
                format!("ダウンロードした Zip アーカイブが無効または破損しています：{detail}")
            }
        }
    }

    /// The downloaded Tar.gz archive failed structural validation.
    pub(crate) fn download_invalid_tar_gz(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("下载的 Tar.gz 压缩包无效或已损坏：{detail}"),
            Self::EnUs => {
                format!("The downloaded Tar.gz archive is invalid or corrupted: {detail}")
            }
            Self::RuRu => {
                format!("Скачанный Tar.gz-архив недействителен или повреждён: {detail}")
            }
            Self::JaJp => {
                format!("ダウンロードした Tar.gz アーカイブが無効または破損しています：{detail}")
            }
        }
    }

    /// The blocking validation task for a finished download failed to run.
    pub(crate) fn download_verify_task_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("下载文件校验任务失败：{detail}"),
            Self::EnUs => format!("The download verification task failed: {detail}"),
            Self::RuRu => format!("Не удалось выполнить проверку скачанного файла: {detail}"),
            Self::JaJp => format!("ダウンロードファイルの検証タスクに失敗しました：{detail}"),
        }
    }

    /// Every fallback URL failed or none was configured.
    pub(crate) fn download_no_urls(self) -> &'static str {
        match self {
            Self::ZhCn => "没有可用的下载地址",
            Self::EnUs => "No download URL is available",
            Self::RuRu => "Нет доступных адресов для скачивания",
            Self::JaJp => "利用可能なダウンロード URL がありません",
        }
    }

    /// Reading the finished download's metadata failed.
    pub(crate) fn download_file_info_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("无法读取下载文件信息：{detail}"),
            Self::EnUs => format!("Failed to read the downloaded file information: {detail}"),
            Self::RuRu => format!("Не удалось прочитать сведения о скачанном файле: {detail}"),
            Self::JaJp => format!("ダウンロードファイルの情報を読み取れません：{detail}"),
        }
    }

    /// The byte count on disk differs from the bytes written.
    pub(crate) fn download_incomplete(self, written: u64, actual: u64) -> String {
        match self {
            Self::ZhCn => format!("下载文件写入不完整：记录 {written} 字节，实际 {actual} 字节"),
            Self::EnUs => {
                format!(
                    "The download was incomplete: {written} bytes recorded, {actual} bytes on disk"
                )
            }
            Self::RuRu => {
                format!(
                    "Файл записан не полностью: записано {written} байт, фактически {actual} байт"
                )
            }
            Self::JaJp => {
                format!("ダウンロードファイルの書き込みが不完全です：記録 {written} バイト、実際 {actual} バイト")
            }
        }
    }

    /// The byte count on disk differs from the size the server declared.
    pub(crate) fn download_size_mismatch(self, expected: u64, actual: u64) -> String {
        match self {
            Self::ZhCn => {
                format!("下载文件大小与服务器声明不一致：期望 {expected} 字节，实际 {actual} 字节")
            }
            Self::EnUs => {
                format!("The download size does not match the server declaration: expected {expected} bytes, got {actual} bytes")
            }
            Self::RuRu => {
                format!("Размер файла не совпадает с заявленным сервером: ожидалось {expected} байт, фактически {actual} байт")
            }
            Self::JaJp => {
                format!("ダウンロードファイルのサイズがサーバーの宣言と一致しません：期待 {expected} バイト、実際 {actual} バイト")
            }
        }
    }

    /// The finished download is zero bytes.
    pub(crate) fn download_empty(self) -> &'static str {
        match self {
            Self::ZhCn => "下载文件为空",
            Self::EnUs => "The downloaded file is empty",
            Self::RuRu => "Скачанный файл пуст",
            Self::JaJp => "ダウンロードファイルが空です",
        }
    }

    // === Network, probe, and proxy ===========================================

    /// Building the reqwest client failed.
    pub(crate) fn http_client_build_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("创建网络客户端失败：{detail}"),
            Self::EnUs => format!("Failed to create the HTTP client: {detail}"),
            Self::RuRu => format!("Не удалось создать сетевой клиент: {detail}"),
            Self::JaJp => format!("ネットワーククライアントの作成に失敗しました：{detail}"),
        }
    }

    /// A connectivity probe URL could not be parsed.
    pub(crate) fn probe_target_invalid(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("探测目标地址无效：{detail}"),
            Self::EnUs => format!("The probe target address is invalid: {detail}"),
            Self::RuRu => format!("Недействительный адрес цели проверки: {detail}"),
            Self::JaJp => format!("プローブ対象のアドレスが無効です：{detail}"),
        }
    }

    /// A connectivity probe URL used a non-HTTP scheme.
    pub(crate) fn probe_scheme_unsupported(self) -> &'static str {
        match self {
            Self::ZhCn => "仅支持 HTTP 或 HTTPS 探测目标",
            Self::EnUs => "Only HTTP or HTTPS probe targets are supported",
            Self::RuRu => "Поддерживаются только цели проверки HTTP или HTTPS",
            Self::JaJp => "HTTP または HTTPS のプローブ対象のみサポートしています",
        }
    }

    /// A connectivity probe URL has no host name.
    pub(crate) fn probe_host_missing(self) -> &'static str {
        match self {
            Self::ZhCn => "探测目标缺少主机名",
            Self::EnUs => "The probe target is missing a host name",
            Self::RuRu => "В адресе цели проверки отсутствует имя хоста",
            Self::JaJp => "プローブ対象にホスト名がありません",
        }
    }

    /// A connectivity probe target points at a local or internal address.
    pub(crate) fn probe_target_denied(self) -> &'static str {
        match self {
            Self::ZhCn => "探测目标地址不被允许",
            Self::EnUs => "The probe target address is not allowed",
            Self::RuRu => "Адрес цели проверки не разрешён",
            Self::JaJp => "プローブ対象のアドレスは許可されていません",
        }
    }

    /// DNS resolution for a probe target failed.
    pub(crate) fn probe_resolve_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("解析探测目标失败：{detail}"),
            Self::EnUs => format!("Failed to resolve the probe target: {detail}"),
            Self::RuRu => format!("Не удалось разрешить адрес цели проверки: {detail}"),
            Self::JaJp => format!("プローブ対象の解決に失敗しました：{detail}"),
        }
    }

    /// DNS resolution for a probe target returned no addresses.
    pub(crate) fn probe_unresolvable(self) -> &'static str {
        match self {
            Self::ZhCn => "无法解析探测目标地址",
            Self::EnUs => "The probe target address could not be resolved",
            Self::RuRu => "Не удалось определить адрес цели проверки",
            Self::JaJp => "プローブ対象のアドレスを解決できません",
        }
    }

    /// A redirect Location header could not be resolved.
    pub(crate) fn probe_redirect_invalid(self) -> &'static str {
        match self {
            Self::ZhCn => "重定向目标无效",
            Self::EnUs => "The redirect target is invalid",
            Self::RuRu => "Недействительная цель перенаправления",
            Self::JaJp => "リダイレクト先が無効です",
        }
    }

    /// A probe followed too many redirects.
    pub(crate) fn probe_too_many_redirects(self) -> &'static str {
        match self {
            Self::ZhCn => "探测目标重定向次数过多",
            Self::EnUs => "Too many redirects for the probe target",
            Self::RuRu => "Слишком много перенаправлений у цели проверки",
            Self::JaJp => "プローブ対象のリダイレクトが多すぎます",
        }
    }

    /// The configured proxy address is invalid.
    pub(crate) fn proxy_address_invalid(self) -> &'static str {
        match self {
            Self::ZhCn => "代理地址无效",
            Self::EnUs => "The proxy address is invalid",
            Self::RuRu => "Недействительный адрес прокси",
            Self::JaJp => "プロキシアドレスが無効です",
        }
    }

    /// The configured proxy address is invalid, with the parser's detail.
    pub(crate) fn proxy_address_invalid_with(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("代理地址无效：{detail}"),
            Self::EnUs => format!("The proxy address is invalid: {detail}"),
            Self::RuRu => format!("Недействительный адрес прокси: {detail}"),
            Self::JaJp => format!("プロキシアドレスが無効です：{detail}"),
        }
    }

    /// The configured proxy URL uses an unsupported scheme.
    pub(crate) fn proxy_scheme_unsupported(self) -> &'static str {
        match self {
            Self::ZhCn => "代理地址仅支持 http/https/socks/socks4/socks4a/socks5/socks5h 协议",
            Self::EnUs => {
                "The proxy address only supports the http/https/socks/socks4/socks4a/socks5/socks5h schemes"
            }
            Self::RuRu => {
                "Адрес прокси поддерживает только схемы http/https/socks/socks4/socks4a/socks5/socks5h"
            }
            Self::JaJp => {
                "プロキシアドレスは http/https/socks/socks4/socks4a/socks5/socks5h スキームのみサポートしています"
            }
        }
    }

    /// Both connectivity test URLs failed through the configured proxy.
    pub(crate) fn proxy_test_failed(self) -> &'static str {
        match self {
            Self::ZhCn => "代理配置错误，无法连接 cloudflare.com 或 baidu.com",
            Self::EnUs => {
                "The proxy configuration is broken; cannot reach cloudflare.com or baidu.com"
            }
            Self::RuRu => {
                "Ошибка конфигурации прокси: не удаётся подключиться к cloudflare.com или baidu.com"
            }
            Self::JaJp => {
                "プロキシ設定に問題があり、cloudflare.com または baidu.com に接続できません"
            }
        }
    }

    // === Data directory and folders ==========================================

    /// The data directory path is empty.
    pub(crate) fn data_dir_empty(self) -> &'static str {
        match self {
            Self::ZhCn => "数据目录不能为空",
            Self::EnUs => "The data directory cannot be empty",
            Self::RuRu => "Каталог данных не может быть пустым",
            Self::JaJp => "データディレクトリを空にすることはできません",
        }
    }

    /// The data directory path is not absolute.
    pub(crate) fn data_dir_not_absolute(self) -> &'static str {
        match self {
            Self::ZhCn => "数据目录必须是绝对路径",
            Self::EnUs => "The data directory must be an absolute path",
            Self::RuRu => "Каталог данных должен быть абсолютным путём",
            Self::JaJp => "データディレクトリは絶対パスである必要があります",
        }
    }

    /// The chosen data directory path already exists as a file.
    pub(crate) fn data_dir_is_file(self) -> &'static str {
        match self {
            Self::ZhCn => "目标路径已存在且是一个文件，请选择一个文件夹",
            Self::EnUs => "The target path already exists and is a file; choose a folder",
            Self::RuRu => "Целевой путь уже существует и является файлом; выберите папку",
            Self::JaJp => "対象パスは既に存在しファイルです。フォルダーを選択してください",
        }
    }

    /// The OS config directory could not be determined.
    pub(crate) fn config_dir_unknown(self) -> &'static str {
        match self {
            Self::ZhCn => "无法确定应用配置目录，请检查操作系统环境后重试",
            Self::EnUs => {
                "The app config directory could not be determined; check the OS environment and try again"
            }
            Self::RuRu => {
                "Не удалось определить каталог конфигурации приложения; проверьте окружение ОС и повторите попытку"
            }
            Self::JaJp => {
                "アプリの設定ディレクトリを特定できません。OS 環境を確認してから再試行してください"
            }
        }
    }

    /// The data directory cannot change while instances are running.
    pub(crate) fn data_dir_change_running(self) -> &'static str {
        match self {
            Self::ZhCn => "请先停止所有运行中的实例，再更改数据目录",
            Self::EnUs => "Stop all running instances before changing the data directory",
            Self::RuRu => "Остановите все запущенные экземпляры перед сменой каталога данных",
            Self::JaJp => {
                "データディレクトリを変更する前に、実行中のすべてのインスタンスを停止してください"
            }
        }
    }

    /// The new data directory equals the current one.
    pub(crate) fn data_dir_unchanged(self) -> &'static str {
        match self {
            Self::ZhCn => "新数据目录与当前数据目录相同",
            Self::EnUs => "The new data directory is the same as the current one",
            Self::RuRu => "Новый каталог данных совпадает с текущим",
            Self::JaJp => "新しいデータディレクトリは現在のものと同じです",
        }
    }

    /// The folder to open does not exist.
    pub(crate) fn folder_not_found(self) -> &'static str {
        match self {
            Self::ZhCn => "目标文件夹不存在",
            Self::EnUs => "The target folder does not exist",
            Self::RuRu => "Целевая папка не существует",
            Self::JaJp => "対象フォルダーが存在しません",
        }
    }

    /// Only folders inside the data directory may be opened.
    pub(crate) fn folder_outside_data_dir(self) -> &'static str {
        match self {
            Self::ZhCn => "只能打开数据目录内的文件夹",
            Self::EnUs => "Only folders inside the data directory can be opened",
            Self::RuRu => "Можно открывать только папки внутри каталога данных",
            Self::JaJp => "データディレクトリ内のフォルダーのみ開けます",
        }
    }

    // === Lock check ==========================================================

    /// The Restart Manager session limit prevented a lock check.
    #[cfg(target_os = "windows")]
    pub(crate) fn lock_check_max_sessions(self) -> &'static str {
        match self {
            Self::ZhCn => "系统 Restart Manager 会话数已达上限，无法检测占用状态",
            Self::EnUs => {
                "The system Restart Manager session limit was reached; lock state cannot be checked"
            }
            Self::RuRu => {
                "Достигнут предел сеансов Restart Manager; не удаётся проверить состояние блокировки"
            }
            Self::JaJp => {
                "システムの Restart Manager セッション数が上限に達したため、占有状態を検出できません"
            }
        }
    }

    /// The lock check itself failed.
    #[cfg(target_os = "windows")]
    pub(crate) fn lock_check_failed(self) -> &'static str {
        match self {
            Self::ZhCn => "目标路径占用状态检测失败",
            Self::EnUs => "Failed to check whether the target path is locked",
            Self::RuRu => "Не удалось проверить, заблокирован ли целевой путь",
            Self::JaJp => "対象パスの占有状態の検出に失敗しました",
        }
    }

    /// The target path is locked by other processes.
    #[cfg(target_os = "windows")]
    pub(crate) fn lock_target_locked(self) -> &'static str {
        match self {
            Self::ZhCn => "目标路径被占用，请关闭相关进程后重试",
            Self::EnUs => "The target path is locked; close the related processes and try again",
            Self::RuRu => "Целевой путь занят; закройте связанные процессы и повторите попытку",
            Self::JaJp => "対象パスが占有されています。関連プロセスを閉じてから再試行してください",
        }
    }

    // === Scheduler ===========================================================

    /// A one-time job was saved without an execution time.
    pub(crate) fn schedule_run_at_required(self) -> &'static str {
        match self {
            Self::ZhCn => "请选择执行时间",
            Self::EnUs => "Choose an execution time",
            Self::RuRu => "Выберите время выполнения",
            Self::JaJp => "実行時刻を選択してください",
        }
    }

    /// The execution time string could not be parsed.
    pub(crate) fn schedule_time_invalid(self) -> &'static str {
        match self {
            Self::ZhCn => "执行时间格式无效",
            Self::EnUs => "The execution time format is invalid",
            Self::RuRu => "Недействительный формат времени выполнения",
            Self::JaJp => "実行時刻の形式が無効です",
        }
    }

    /// A one-time job was scheduled in the past.
    pub(crate) fn schedule_time_in_past(self) -> &'static str {
        match self {
            Self::ZhCn => "执行时间必须晚于当前时间",
            Self::EnUs => "The execution time must be in the future",
            Self::RuRu => "Время выполнения должно быть позже текущего момента",
            Self::JaJp => "実行時刻は現在時刻より後である必要があります",
        }
    }

    /// An interval job was saved without an interval.
    pub(crate) fn schedule_interval_required(self) -> &'static str {
        match self {
            Self::ZhCn => "请填写执行间隔",
            Self::EnUs => "Enter an execution interval",
            Self::RuRu => "Укажите интервал выполнения",
            Self::JaJp => "実行間隔を入力してください",
        }
    }

    /// The execution interval is outside the allowed range.
    pub(crate) fn schedule_interval_out_of_range(self) -> &'static str {
        match self {
            Self::ZhCn => "执行间隔超出允许范围",
            Self::EnUs => "The execution interval is out of the allowed range",
            Self::RuRu => "Интервал выполнения выходит за допустимый диапазон",
            Self::JaJp => "実行間隔が許容範囲を超えています",
        }
    }

    /// The weekday value is outside 0-6.
    pub(crate) fn schedule_weekday_invalid(self) -> &'static str {
        match self {
            Self::ZhCn => "星期取值无效",
            Self::EnUs => "The weekday value is invalid",
            Self::RuRu => "Недействительное значение дня недели",
            Self::JaJp => "曜日の値が無効です",
        }
    }

    /// The scheduled job id was not found.
    pub(crate) fn schedule_job_not_found(self) -> &'static str {
        match self {
            Self::ZhCn => "定时任务不存在",
            Self::EnUs => "The scheduled job does not exist",
            Self::RuRu => "Запланированная задача не существует",
            Self::JaJp => "スケジュールタスクが存在しません",
        }
    }

    /// Enabling a job that has no future run time.
    pub(crate) fn schedule_no_next_run(self) -> &'static str {
        match self {
            Self::ZhCn => "该任务已没有可执行的下次时间",
            Self::EnUs => "This job has no future run time",
            Self::RuRu => "У этой задачи больше нет времени следующего запуска",
            Self::JaJp => "このタスクには次の実行時刻がありません",
        }
    }

    // === Task center =========================================================

    /// The task was cancelled by the user.
    pub(crate) fn task_cancelled(self) -> &'static str {
        match self {
            Self::ZhCn => "任务已取消",
            Self::EnUs => "The task was cancelled",
            Self::RuRu => "Задача отменена",
            Self::JaJp => "タスクはキャンセルされました",
        }
    }

    /// A task with the same target is already active.
    pub(crate) fn task_already_active(self) -> &'static str {
        match self {
            Self::ZhCn => "该任务已在进行中",
            Self::EnUs => "This task is already in progress",
            Self::RuRu => "Эта задача уже выполняется",
            Self::JaJp => "このタスクはすでに実行中です",
        }
    }

    /// The task id was not found.
    pub(crate) fn task_not_found(self) -> &'static str {
        match self {
            Self::ZhCn => "任务不存在",
            Self::EnUs => "The task does not exist",
            Self::RuRu => "Задача не существует",
            Self::JaJp => "タスクが存在しません",
        }
    }

    /// The task cannot be removed while it is active.
    pub(crate) fn task_still_running(self) -> &'static str {
        match self {
            Self::ZhCn => "任务仍在运行",
            Self::EnUs => "The task is still running",
            Self::RuRu => "Задача всё ещё выполняется",
            Self::JaJp => "タスクはまだ実行中です",
        }
    }

    /// No active task runtime exists for the id.
    pub(crate) fn task_not_running(self) -> &'static str {
        match self {
            Self::ZhCn => "没有正在运行的任务",
            Self::EnUs => "No task is running",
            Self::RuRu => "Нет выполняющихся задач",
            Self::JaJp => "実行中のタスクはありません",
        }
    }

    /// The task does not support cancellation.
    pub(crate) fn task_not_cancellable(self) -> &'static str {
        match self {
            Self::ZhCn => "该任务不支持取消",
            Self::EnUs => "This task cannot be cancelled",
            Self::RuRu => "Эту задачу нельзя отменить",
            Self::JaJp => "このタスクはキャンセルできません",
        }
    }

    /// The task does not support pausing.
    pub(crate) fn task_not_pausable(self) -> &'static str {
        match self {
            Self::ZhCn => "该任务不支持暂停",
            Self::EnUs => "This task cannot be paused",
            Self::RuRu => "Эту задачу нельзя приостановить",
            Self::JaJp => "このタスクは一時停止できません",
        }
    }

    /// Only a running task can be paused.
    pub(crate) fn task_pause_not_running(self) -> &'static str {
        match self {
            Self::ZhCn => "只有运行中的任务可以暂停",
            Self::EnUs => "Only a running task can be paused",
            Self::RuRu => "Приостановить можно только выполняющуюся задачу",
            Self::JaJp => "実行中のタスクのみ一時停止できます",
        }
    }

    /// Only a paused task can be resumed.
    pub(crate) fn task_resume_not_paused(self) -> &'static str {
        match self {
            Self::ZhCn => "只有已暂停的任务可以继续",
            Self::EnUs => "Only a paused task can be resumed",
            Self::RuRu => "Возобновить можно только приостановленную задачу",
            Self::JaJp => "一時停止中のタスクのみ再開できます",
        }
    }

    // === Backup and restore ==================================================

    /// Placeholder instance name for a backup whose metadata cannot be read.
    pub(crate) fn backup_corrupted_placeholder(self) -> &'static str {
        match self {
            Self::ZhCn => "（损坏备份）",
            Self::EnUs => "(Corrupted backup)",
            Self::RuRu => "(повреждённая резервная копия)",
            Self::JaJp => "（破損したバックアップ）",
        }
    }

    /// Note recorded on the automatic pre-restore safety backup.
    pub(crate) fn backup_safety_note(self, name: &str) -> String {
        match self {
            Self::ZhCn => format!("恢复前安全备份：{name}。"),
            Self::EnUs => format!("Pre-restore safety backup: {name}."),
            Self::RuRu => format!("Страховочная копия перед восстановлением: {name}."),
            Self::JaJp => format!("復元前のセーフティバックアップ：{name}。"),
        }
    }

    /// Note recorded when no safety backup was needed before a restore.
    pub(crate) fn backup_safety_note_none(self) -> &'static str {
        match self {
            Self::ZhCn => "实例原本没有数据目录，未创建恢复前安全备份。",
            Self::EnUs => {
                "The instance had no data directory, so no pre-restore safety backup was created."
            }
            Self::RuRu => {
                "У экземпляра не было каталога данных, поэтому страховочная копия перед восстановлением не создавалась."
            }
            Self::JaJp => {
                "インスタンスにデータディレクトリがなかったため、復元前のセーフティバックアップは作成されませんでした。"
            }
        }
    }

    /// The staged backup's data root is not a regular directory.
    pub(crate) fn backup_data_root_not_dir(self) -> &'static str {
        match self {
            Self::ZhCn => "备份的 data 根路径不是普通目录，已拒绝恢复",
            Self::EnUs => "The backup's data root is not a regular directory; restore was refused",
            Self::RuRu => {
                "Корень data в резервной копии не является обычным каталогом; восстановление отклонено"
            }
            Self::JaJp => {
                "バックアップの data ルートが通常のディレクトリではないため、復元を拒否しました"
            }
        }
    }

    /// The pre-restore safety backup failed, so the restore was aborted.
    pub(crate) fn backup_safety_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("恢复前安全备份失败，已中止恢复：{detail}"),
            Self::EnUs => {
                format!(
                    "The pre-restore safety backup failed, so the restore was aborted: {detail}"
                )
            }
            Self::RuRu => {
                format!("Не удалось создать страховочную копию перед восстановлением, восстановление прервано: {detail}")
            }
            Self::JaJp => {
                format!(
                    "復元前のセーフティバックアップに失敗したため、復元を中止しました：{detail}"
                )
            }
        }
    }

    /// Updating the instance version after a restore failed; data was rolled back.
    pub(crate) fn backup_version_update_failed_rolled_back(
        self,
        detail: &str,
        note: &str,
    ) -> String {
        match self {
            Self::ZhCn => format!("恢复后更新实例版本失败，已回滚数据：{detail}。{note}"),
            Self::EnUs => {
                format!("Updating the instance version after the restore failed; the data was rolled back: {detail}. {note}")
            }
            Self::RuRu => {
                format!("Не удалось обновить версию экземпляра после восстановления; данные откачены: {detail}. {note}")
            }
            Self::JaJp => {
                format!("復元後のインスタンスバージョン更新に失敗したため、データをロールバックしました：{detail}。{note}")
            }
        }
    }

    /// The post-restore version update and the data rollback both failed.
    pub(crate) fn backup_version_update_failed_rollback_failed(
        self,
        detail: &str,
        rollback: &str,
        note: &str,
    ) -> String {
        match self {
            Self::ZhCn => {
                format!("恢复后更新实例版本失败（{detail}），且回滚数据失败（{rollback}）。{note}")
            }
            Self::EnUs => {
                format!("Updating the instance version after the restore failed ({detail}), and rolling the data back also failed ({rollback}). {note}")
            }
            Self::RuRu => {
                format!("Не удалось обновить версию экземпляра после восстановления ({detail}), и откат данных также не удался ({rollback}). {note}")
            }
            Self::JaJp => {
                format!("復元後のインスタンスバージョン更新に失敗し（{detail}）、データのロールバックにも失敗しました（{rollback}）。{note}")
            }
        }
    }

    /// The backup belongs to a different instance than the restore target.
    pub(crate) fn backup_instance_mismatch(self) -> &'static str {
        match self {
            Self::ZhCn => "备份与目标实例不匹配，已中止恢复",
            Self::EnUs => "The backup does not match the target instance; restore was aborted",
            Self::RuRu => {
                "Резервная копия не соответствует целевому экземпляру; восстановление прервано"
            }
            Self::JaJp => "バックアップが対象インスタンスと一致しないため、復元を中止しました",
        }
    }

    /// An unfinished upgrade left an automatic backup; block starting the instance.
    pub(crate) fn pending_auto_backup_start(self, filename: &str, path: &str) -> String {
        match self {
            Self::ZhCn => format!(
                "检测到未处理的自动备份 {filename}（{path}）。这通常表示上次升降级的数据还原失败。请先在“备份管理”中手动恢复该备份并确认数据，再启动实例。"
            ),
            Self::EnUs => format!(
                "An unhandled automatic backup {filename} ({path}) was detected. This usually means the data restore of the last version change failed. Restore this backup manually in \"Backup Management\" and verify the data before starting the instance."
            ),
            Self::RuRu => format!(
                "Обнаружена необработанная автоматическая резервная копия {filename} ({path}). Обычно это означает, что восстановление данных при прошлой смене версии не удалось. Сначала восстановите эту копию вручную в разделе «Управление резервными копиями» и проверьте данные, затем запускайте экземпляр."
            ),
            Self::JaJp => format!(
                "未処理の自動バックアップ {filename}（{path}）が検出されました。通常、前回のバージョン変更でのデータ復元に失敗したことを意味します。「バックアップ管理」でこのバックアップを手動で復元してデータを確認してから、インスタンスを起動してください。"
            ),
        }
    }

    /// An unfinished upgrade left an automatic backup; block another version change.
    pub(crate) fn pending_auto_backup_update(self, filename: &str, path: &str) -> String {
        match self {
            Self::ZhCn => format!(
                "检测到未处理的自动备份 {filename}（{path}）。这通常表示上次升降级的数据还原失败。请先在“备份管理”中手动恢复该备份并确认数据，再继续升降级。"
            ),
            Self::EnUs => format!(
                "An unhandled automatic backup {filename} ({path}) was detected. This usually means the data restore of the last version change failed. Restore this backup manually in \"Backup Management\" and verify the data before continuing the version change."
            ),
            Self::RuRu => format!(
                "Обнаружена необработанная автоматическая резервная копия {filename} ({path}). Обычно это означает, что восстановление данных при прошлой смене версии не удалось. Сначала восстановите эту копию вручную в разделе «Управление резервными копиями» и проверьте данные, затем продолжайте смену версии."
            ),
            Self::JaJp => format!(
                "未処理の自動バックアップ {filename}（{path}）が検出されました。通常、前回のバージョン変更でのデータ復元に失敗したことを意味します。「バックアップ管理」でこのバックアップを手動で復元してデータを確認してから、バージョン変更を続行してください。"
            ),
        }
    }

    /// Hot backup created the archive but failed to restart the instance.
    pub(crate) fn hot_backup_restart_failed(self, error: &str) -> String {
        match self {
            Self::ZhCn => format!("备份已创建，但重启实例失败：{error}"),
            Self::EnUs => {
                format!("The backup was created, but restarting the instance failed: {error}")
            }
            Self::RuRu => {
                format!("Резервная копия создана, но не удалось перезапустить экземпляр: {error}")
            }
            Self::JaJp => {
                format!(
                    "バックアップは作成されましたが、インスタンスの再起動に失敗しました：{error}"
                )
            }
        }
    }

    /// Hot backup failed after stopping the instance, and the restart that
    /// should have restored the original state failed as well.
    pub(crate) fn hot_backup_failed_and_restart_failed(
        self,
        backup_error: &str,
        restart_error: &str,
    ) -> String {
        match self {
            Self::ZhCn => {
                format!("备份失败：{backup_error}；随后重启实例也失败：{restart_error}")
            }
            Self::EnUs => format!(
                "The backup failed: {backup_error}; restarting the instance afterwards also failed: {restart_error}"
            ),
            Self::RuRu => format!(
                "Резервное копирование не удалось: {backup_error}; последующий перезапуск экземпляра также не удался: {restart_error}"
            ),
            Self::JaJp => format!(
                "バックアップに失敗しました：{backup_error}。その後のインスタンス再起動にも失敗しました：{restart_error}"
            ),
        }
    }

    /// Restoring the automatic backup after a version change failed.
    pub(crate) fn auto_backup_restore_failed(self, path: &str, detail: &str) -> String {
        match self {
            Self::ZhCn => format!(
                "自动备份还原失败，已保留备份 {path}。请在“备份管理”中手动恢复该备份并确认数据。原始错误：{detail}"
            ),
            Self::EnUs => format!(
                "Restoring the automatic backup failed; the backup was kept at {path}. Restore it manually in \"Backup Management\" and verify the data. Original error: {detail}"
            ),
            Self::RuRu => format!(
                "Не удалось восстановить автоматическую резервную копию; копия сохранена по пути {path}. Восстановите её вручную в разделе «Управление резервными копиями» и проверьте данные. Исходная ошибка: {detail}"
            ),
            Self::JaJp => format!(
                "自動バックアップの復元に失敗しました。バックアップは {path} に保持されています。「バックアップ管理」で手動で復元してデータを確認してください。元のエラー：{detail}"
            ),
        }
    }

    // === Instance and component commands =====================================

    /// The instance core folder does not exist yet.
    pub(crate) fn instance_core_missing(self) -> &'static str {
        match self {
            Self::ZhCn => "实例 core 文件夹不存在，可以尝试先运行一次实例后再打开。",
            Self::EnUs => {
                "The instance core folder does not exist; try running the instance once before opening it."
            }
            Self::RuRu => {
                "Папка core экземпляра не существует; попробуйте сначала запустить экземпляр, затем открыть её."
            }
            Self::JaJp => {
                "インスタンスの core フォルダーが存在しません。先にインスタンスを一度実行してから開いてください。"
            }
        }
    }

    /// A data-management blocking task failed to run.
    pub(crate) fn data_task_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("数据管理后台任务失败：{detail}"),
            Self::EnUs => format!("The data management background task failed: {detail}"),
            Self::RuRu => {
                format!("Фоновая задача управления данными завершилась ошибкой: {detail}")
            }
            Self::JaJp => format!("データ管理のバックグラウンドタスクに失敗しました：{detail}"),
        }
    }

    /// Enabling uv-based dependency installs requires the uv component.
    pub(crate) fn uv_required_for_deps(self) -> &'static str {
        match self {
            Self::ZhCn => "uv 组件未安装，无法启用 uv 安装依赖",
            Self::EnUs => {
                "The uv component is not installed, so uv cannot be enabled for dependency installation"
            }
            Self::RuRu => {
                "Компонент uv не установлен, поэтому нельзя включить установку зависимостей через uv"
            }
            Self::JaJp => {
                "uv コンポーネントがインストールされていないため、uv による依存関係のインストールを有効にできません"
            }
        }
    }

    /// check_lock was called without an instance id.
    pub(crate) fn check_lock_missing_instance(self) -> &'static str {
        match self {
            Self::ZhCn => "check_lock 缺少 instance_id",
            Self::EnUs => "check_lock is missing instance_id",
            Self::RuRu => "В check_lock отсутствует instance_id",
            Self::JaJp => "check_lock に instance_id がありません",
        }
    }

    /// check_lock was called without a backup path.
    pub(crate) fn check_lock_missing_backup(self) -> &'static str {
        match self {
            Self::ZhCn => "check_lock 缺少 backup_path",
            Self::EnUs => "check_lock is missing backup_path",
            Self::RuRu => "В check_lock отсутствует backup_path",
            Self::JaJp => "check_lock に backup_path がありません",
        }
    }

    /// The uv component is not installed.
    pub(crate) fn uv_not_installed(self) -> &'static str {
        match self {
            Self::ZhCn => "uv 组件未安装",
            Self::EnUs => "The uv component is not installed",
            Self::RuRu => "Компонент uv не установлен",
            Self::JaJp => "uv コンポーネントがインストールされていません",
        }
    }

    /// The uv cache cleaning process could not be started.
    pub(crate) fn uv_cache_run_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("无法运行 uv 缓存清理：{detail}"),
            Self::EnUs => format!("Failed to run uv cache cleaning: {detail}"),
            Self::RuRu => format!("Не удалось запустить очистку кэша uv: {detail}"),
            Self::JaJp => format!("uv キャッシュのクリーンアップを実行できません：{detail}"),
        }
    }

    /// The uv cache cleaning process exited with an error.
    pub(crate) fn uv_cache_clean_failed(self, status: &str, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("uv 缓存清理失败（{status}）：{detail}"),
            Self::EnUs => format!("uv cache cleaning failed ({status}): {detail}"),
            Self::RuRu => format!("Очистка кэша uv завершилась ошибкой ({status}): {detail}"),
            Self::JaJp => {
                format!("uv キャッシュのクリーンアップに失敗しました（{status}）：{detail}")
            }
        }
    }

    // === Skills ==============================================================

    /// The skill name violates the naming rules.
    pub(crate) fn skill_name_invalid(self, name: &str) -> String {
        match self {
            Self::ZhCn => {
                format!("技能名称不合法：“{name}”（仅允许字母、数字、下划线、点和中划线）")
            }
            Self::EnUs => format!(
                "Invalid skill name: \"{name}\" (only letters, digits, underscores, dots, and hyphens are allowed)"
            ),
            Self::RuRu => format!(
                "Недопустимое имя навыка: «{name}» (разрешены только буквы, цифры, подчёркивания, точки и дефисы)"
            ),
            Self::JaJp => {
                format!("スキル名が無効です：「{name}」（使用できるのは英数字、アンダースコア、ドット、ハイフンのみです）")
            }
        }
    }

    /// Serializing skills.json failed.
    pub(crate) fn skill_config_serialize_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("序列化技能配置失败：{detail}"),
            Self::EnUs => format!("Failed to serialize the skill configuration: {detail}"),
            Self::RuRu => format!("Не удалось сериализовать конфигурацию навыков: {detail}"),
            Self::JaJp => format!("スキル設定のシリアル化に失敗しました：{detail}"),
        }
    }

    /// Writing skills.json failed.
    pub(crate) fn skill_config_write_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("写入技能配置失败：{detail}"),
            Self::EnUs => format!("Failed to write the skill configuration: {detail}"),
            Self::RuRu => format!("Не удалось записать конфигурацию навыков: {detail}"),
            Self::JaJp => format!("スキル設定の書き込みに失敗しました：{detail}"),
        }
    }

    /// The skill does not exist.
    pub(crate) fn skill_not_found(self, name: &str) -> String {
        match self {
            Self::ZhCn => format!("技能 {name} 不存在。"),
            Self::EnUs => format!("The skill {name} does not exist."),
            Self::RuRu => format!("Навык {name} не существует."),
            Self::JaJp => format!("スキル {name} は存在しません。"),
        }
    }

    /// The skill file path is invalid.
    pub(crate) fn skill_path_invalid(self) -> &'static str {
        match self {
            Self::ZhCn => "文件路径不合法。",
            Self::EnUs => "The file path is invalid.",
            Self::RuRu => "Недопустимый путь к файлу.",
            Self::JaJp => "ファイルパスが無効です。",
        }
    }

    /// The skill directory does not exist.
    pub(crate) fn skill_dir_missing(self) -> &'static str {
        match self {
            Self::ZhCn => "目录不存在。",
            Self::EnUs => "The directory does not exist.",
            Self::RuRu => "Каталог не существует.",
            Self::JaJp => "ディレクトリが存在しません。",
        }
    }

    /// Reading a skill directory failed.
    pub(crate) fn skill_dir_read_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("读取目录失败：{detail}"),
            Self::EnUs => format!("Failed to read the directory: {detail}"),
            Self::RuRu => format!("Не удалось прочитать каталог: {detail}"),
            Self::JaJp => format!("ディレクトリの読み取りに失敗しました：{detail}"),
        }
    }

    /// The skill file does not exist.
    pub(crate) fn skill_file_missing(self) -> &'static str {
        match self {
            Self::ZhCn => "文件不存在。",
            Self::EnUs => "The file does not exist.",
            Self::RuRu => "Файл не существует.",
            Self::JaJp => "ファイルが存在しません。",
        }
    }

    /// Reading a skill file failed.
    pub(crate) fn skill_file_read_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("读取文件失败：{detail}"),
            Self::EnUs => format!("Failed to read the file: {detail}"),
            Self::RuRu => format!("Не удалось прочитать файл: {detail}"),
            Self::JaJp => format!("ファイルの読み取りに失敗しました：{detail}"),
        }
    }

    /// The skill file exceeds the preview size cap.
    pub(crate) fn skill_file_too_large(self) -> &'static str {
        match self {
            Self::ZhCn => "文件过大，无法预览。",
            Self::EnUs => "The file is too large to preview.",
            Self::RuRu => "Файл слишком большой для предпросмотра.",
            Self::JaJp => "ファイルが大きすぎるためプレビューできません。",
        }
    }

    /// The skill file is not UTF-8 text.
    pub(crate) fn skill_file_not_utf8(self) -> &'static str {
        match self {
            Self::ZhCn => "该文件不是 UTF-8 文本，无法预览。",
            Self::EnUs => "The file is not UTF-8 text and cannot be previewed.",
            Self::RuRu => "Файл не является текстом UTF-8 и не может быть показан.",
            Self::JaJp => "このファイルは UTF-8 テキストではないためプレビューできません。",
        }
    }

    /// Plugin and builtin skills cannot be modified.
    pub(crate) fn skill_readonly(self) -> &'static str {
        match self {
            Self::ZhCn => "插件与内置技能为只读，不能修改。",
            Self::EnUs => "Plugin and built-in skills are read-only and cannot be modified.",
            Self::RuRu => "Навыки плагинов и встроенные навыки доступны только для чтения.",
            Self::JaJp => "プラグインおよび組み込みスキルは読み取り専用のため変更できません。",
        }
    }

    /// Writing a skill file failed.
    pub(crate) fn skill_file_write_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("写入文件失败：{detail}"),
            Self::EnUs => format!("Failed to write the file: {detail}"),
            Self::RuRu => format!("Не удалось записать файл: {detail}"),
            Self::JaJp => format!("ファイルの書き込みに失敗しました：{detail}"),
        }
    }

    /// Deleting a skill failed.
    pub(crate) fn skill_delete_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("删除技能失败：{detail}"),
            Self::EnUs => format!("Failed to delete the skill: {detail}"),
            Self::RuRu => format!("Не удалось удалить навык: {detail}"),
            Self::JaJp => format!("スキルの削除に失敗しました：{detail}"),
        }
    }

    /// Creating a staging directory failed (shared by skill and plugin installs).
    pub(crate) fn staging_create_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("创建暂存目录失败：{detail}"),
            Self::EnUs => format!("Failed to create the staging directory: {detail}"),
            Self::RuRu => format!("Не удалось создать промежуточный каталог: {detail}"),
            Self::JaJp => format!("ステージングディレクトリの作成に失敗しました：{detail}"),
        }
    }

    /// Reading an extraction result failed (shared by skill and plugin installs).
    pub(crate) fn archive_read_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("读取解压结果失败：{detail}"),
            Self::EnUs => format!("Failed to read the extraction result: {detail}"),
            Self::RuRu => format!("Не удалось прочитать результат распаковки: {detail}"),
            Self::JaJp => format!("展開結果の読み取りに失敗しました：{detail}"),
        }
    }

    /// The uploaded archive holds no skill directory with a SKILL.md.
    pub(crate) fn skill_zip_no_skill(self) -> &'static str {
        match self {
            Self::ZhCn => "压缩包内没有包含 SKILL.md 的技能目录，无法安装。",
            Self::EnUs => {
                "The archive contains no skill directory with a SKILL.md, so it cannot be installed."
            }
            Self::RuRu => "В архиве нет каталога навыка с SKILL.md, установка невозможна.",
            Self::JaJp => {
                "アーカイブ内に SKILL.md を含むスキルディレクトリがないためインストールできません。"
            }
        }
    }

    /// The imported skill archive path is not a readable local file.
    pub(crate) fn skill_zip_path_invalid(self) -> &'static str {
        match self {
            Self::ZhCn => "技能压缩包路径无效。",
            Self::EnUs => "The skill archive path is invalid.",
            Self::RuRu => "Недопустимый путь к архиву навыка.",
            Self::JaJp => "スキルアーカイブのパスが無効です。",
        }
    }

    /// Uploading a skill that already exists.
    pub(crate) fn skill_exists(self, name: &str) -> String {
        match self {
            Self::ZhCn => format!("技能 {name} 已存在，上传不会覆盖现有技能。"),
            Self::EnUs => {
                format!("The skill {name} already exists; uploading does not overwrite existing skills.")
            }
            Self::RuRu => {
                format!(
                    "Навык {name} уже существует; загрузка не перезаписывает существующие навыки."
                )
            }
            Self::JaJp => {
                format!(
                    "スキル {name} は既に存在します。アップロードで既存スキルは上書きされません。"
                )
            }
        }
    }

    /// Moving a staged skill into place failed.
    pub(crate) fn skill_install_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("安装技能失败：{detail}"),
            Self::EnUs => format!("Failed to install the skill: {detail}"),
            Self::RuRu => format!("Не удалось установить навык: {detail}"),
            Self::JaJp => format!("スキルのインストールに失敗しました：{detail}"),
        }
    }

    // === Plugins =============================================================

    /// The plugin market URL could not be parsed.
    pub(crate) fn plugin_market_url_invalid(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("插件市场地址无效：{detail}"),
            Self::EnUs => format!("The plugin market address is invalid: {detail}"),
            Self::RuRu => format!("Недействительный адрес каталога плагинов: {detail}"),
            Self::JaJp => format!("プラグインマーケットのアドレスが無効です：{detail}"),
        }
    }

    /// The plugin market returned an error envelope.
    pub(crate) fn plugin_market_error(self, status: i64, body: &str) -> String {
        match self {
            Self::ZhCn => format!("插件市场返回错误 {status}：{body}"),
            Self::EnUs => format!("The plugin market returned an error {status}: {body}"),
            Self::RuRu => format!("Каталог плагинов вернул ошибку {status}: {body}"),
            Self::JaJp => format!("プラグインマーケットがエラー {status} を返しました：{body}"),
        }
    }

    /// Reading a plugin's metadata.yaml failed.
    pub(crate) fn plugin_metadata_read_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("读取插件元数据失败：{detail}"),
            Self::EnUs => format!("Failed to read the plugin metadata: {detail}"),
            Self::RuRu => format!("Не удалось прочитать метаданные плагина: {detail}"),
            Self::JaJp => format!("プラグインメタデータの読み取りに失敗しました：{detail}"),
        }
    }

    /// A plugin's metadata.yaml is malformed.
    pub(crate) fn plugin_metadata_invalid(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("插件元数据格式错误：{detail}"),
            Self::EnUs => format!("The plugin metadata is malformed: {detail}"),
            Self::RuRu => format!("Неверный формат метаданных плагина: {detail}"),
            Self::JaJp => format!("プラグインメタデータの形式が正しくありません：{detail}"),
        }
    }

    /// The plugin directory name violates the naming rules.
    pub(crate) fn plugin_dir_name_invalid(self, name: &str) -> String {
        match self {
            Self::ZhCn => format!(
                "插件目录名不合法：“{name}”（应为字母或下划线开头的字母、数字、下划线组合）"
            ),
            Self::EnUs => format!(
                "Invalid plugin directory name: \"{name}\" (must start with a letter or underscore and contain only letters, digits, and underscores)"
            ),
            Self::RuRu => format!(
                "Недопустимое имя каталога плагина: «{name}» (должно начинаться с буквы или подчёркивания и содержать только буквы, цифры и подчёркивания)"
            ),
            Self::JaJp => format!(
                "プラグインディレクトリ名が無効です：「{name}」（先頭は英字またはアンダースコアで、使用できるのは英数字とアンダースコアのみです）"
            ),
        }
    }

    /// Reading the plugins directory failed.
    pub(crate) fn plugin_dir_read_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("读取插件目录失败：{detail}"),
            Self::EnUs => format!("Failed to read the plugin directory: {detail}"),
            Self::RuRu => format!("Не удалось прочитать каталог плагинов: {detail}"),
            Self::JaJp => format!("プラグインディレクトリの読み取りに失敗しました：{detail}"),
        }
    }

    /// The plugin does not exist.
    pub(crate) fn plugin_not_found(self, name: &str) -> String {
        match self {
            Self::ZhCn => format!("插件 {name} 不存在。"),
            Self::EnUs => format!("The plugin {name} does not exist."),
            Self::RuRu => format!("Плагин {name} не существует."),
            Self::JaJp => format!("プラグイン {name} は存在しません。"),
        }
    }

    /// Deleting a plugin directory failed.
    pub(crate) fn plugin_delete_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("删除插件失败：{detail}"),
            Self::EnUs => format!("Failed to delete the plugin: {detail}"),
            Self::RuRu => format!("Не удалось удалить плагин: {detail}"),
            Self::JaJp => format!("プラグインの削除に失敗しました：{detail}"),
        }
    }

    /// Deleting a plugin's config file failed.
    pub(crate) fn plugin_config_delete_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("删除插件配置失败：{detail}"),
            Self::EnUs => format!("Failed to delete the plugin configuration: {detail}"),
            Self::RuRu => format!("Не удалось удалить конфигурацию плагина: {detail}"),
            Self::JaJp => format!("プラグイン設定の削除に失敗しました：{detail}"),
        }
    }

    /// Deleting a plugin's data directory failed.
    pub(crate) fn plugin_data_delete_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("删除插件数据失败：{detail}"),
            Self::EnUs => format!("Failed to delete the plugin data: {detail}"),
            Self::RuRu => format!("Не удалось удалить данные плагина: {detail}"),
            Self::JaJp => format!("プラグインデータの削除に失敗しました：{detail}"),
        }
    }

    /// The plugin download URL could not be parsed.
    pub(crate) fn plugin_download_url_invalid(self) -> &'static str {
        match self {
            Self::ZhCn => "插件下载地址无效。",
            Self::EnUs => "The plugin download address is invalid.",
            Self::RuRu => "Недействительный адрес скачивания плагина.",
            Self::JaJp => "プラグインのダウンロードアドレスが無効です。",
        }
    }

    /// The plugin download URL is not HTTPS.
    pub(crate) fn plugin_download_url_not_https(self) -> &'static str {
        match self {
            Self::ZhCn => "插件下载地址必须为 HTTPS。",
            Self::EnUs => "The plugin download address must use HTTPS.",
            Self::RuRu => "Адрес скачивания плагина должен использовать HTTPS.",
            Self::JaJp => "プラグインのダウンロードアドレスは HTTPS である必要があります。",
        }
    }

    /// The plugin installation blocking task failed to run.
    pub(crate) fn plugin_install_task_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("插件安装后台任务失败：{detail}"),
            Self::EnUs => format!("The plugin installation background task failed: {detail}"),
            Self::RuRu => {
                format!("Фоновая задача установки плагина завершилась ошибкой: {detail}")
            }
            Self::JaJp => {
                format!("プラグインインストールのバックグラウンドタスクに失敗しました：{detail}")
            }
        }
    }

    /// The target directory exists and belongs to a different plugin.
    pub(crate) fn plugin_dir_conflict(self, name: &str) -> String {
        match self {
            Self::ZhCn => format!("安装失败：目录 {name} 已存在，且不是同一插件。"),
            Self::EnUs => {
                format!("Installation failed: the directory {name} already exists and is not the same plugin.")
            }
            Self::RuRu => {
                format!("Ошибка установки: каталог {name} уже существует и не является тем же плагином.")
            }
            Self::JaJp => {
                format!("インストールに失敗しました：ディレクトリ {name} は既に存在し、同じプラグインではありません。")
            }
        }
    }

    /// The archive has no metadata.yaml and is not a valid plugin.
    pub(crate) fn plugin_metadata_missing(self) -> &'static str {
        match self {
            Self::ZhCn => "压缩包内缺少 metadata.yaml，不是有效的 AstrBot 插件。",
            Self::EnUs => "The archive is missing metadata.yaml and is not a valid AstrBot plugin.",
            Self::RuRu => {
                "В архиве отсутствует metadata.yaml; это не действительный плагин AstrBot."
            }
            Self::JaJp => {
                "アーカイブに metadata.yaml がなく、有効な AstrBot プラグインではありません。"
            }
        }
    }

    /// The plugin's metadata.yaml has no name field.
    pub(crate) fn plugin_metadata_no_name(self) -> &'static str {
        match self {
            Self::ZhCn => "插件 metadata.yaml 缺少 name 字段。",
            Self::EnUs => "The plugin metadata.yaml is missing the name field.",
            Self::RuRu => "В metadata.yaml плагина отсутствует поле name.",
            Self::JaJp => "プラグインの metadata.yaml に name フィールドがありません。",
        }
    }

    /// The plugin directory path has no parent.
    pub(crate) fn plugin_dir_path_invalid(self) -> &'static str {
        match self {
            Self::ZhCn => "插件目录路径无效。",
            Self::EnUs => "The plugin directory path is invalid.",
            Self::RuRu => "Недопустимый путь каталога плагина.",
            Self::JaJp => "プラグインディレクトリのパスが無効です。",
        }
    }

    /// Creating the plugin directory failed.
    pub(crate) fn plugin_dir_create_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("创建插件目录失败：{detail}"),
            Self::EnUs => format!("Failed to create the plugin directory: {detail}"),
            Self::RuRu => format!("Не удалось создать каталог плагина: {detail}"),
            Self::JaJp => format!("プラグインディレクトリの作成に失敗しました：{detail}"),
        }
    }

    /// Backing up the previous plugin before replacement failed.
    pub(crate) fn plugin_backup_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("备份旧插件失败：{detail}"),
            Self::EnUs => format!("Failed to back up the old plugin: {detail}"),
            Self::RuRu => format!("Не удалось создать резервную копию старого плагина: {detail}"),
            Self::JaJp => format!("旧プラグインのバックアップに失敗しました：{detail}"),
        }
    }

    /// Moving the new plugin into place failed.
    pub(crate) fn plugin_move_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("移动插件目录失败：{detail}"),
            Self::EnUs => format!("Failed to move the plugin directory: {detail}"),
            Self::RuRu => format!("Не удалось переместить каталог плагина: {detail}"),
            Self::JaJp => format!("プラグインディレクトリの移動に失敗しました：{detail}"),
        }
    }

    /// Downloading the plugin archive failed.
    pub(crate) fn plugin_download_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("下载插件失败：{detail}"),
            Self::EnUs => format!("Failed to download the plugin: {detail}"),
            Self::RuRu => format!("Не удалось скачать плагин: {detail}"),
            Self::JaJp => format!("プラグインのダウンロードに失敗しました：{detail}"),
        }
    }

    /// The plugin archive download returned an HTTP error.
    pub(crate) fn plugin_download_http(self, status: &str) -> String {
        match self {
            Self::ZhCn => format!("下载插件失败：HTTP {status}"),
            Self::EnUs => format!("Failed to download the plugin: HTTP {status}"),
            Self::RuRu => format!("Не удалось скачать плагин: HTTP {status}"),
            Self::JaJp => format!("プラグインのダウンロードに失敗しました：HTTP {status}"),
        }
    }

    /// Creating the plugin download file failed.
    pub(crate) fn plugin_download_file_create_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("创建下载文件失败：{detail}"),
            Self::EnUs => format!("Failed to create the download file: {detail}"),
            Self::RuRu => format!("Не удалось создать файл загрузки: {detail}"),
            Self::JaJp => format!("ダウンロードファイルの作成に失敗しました：{detail}"),
        }
    }

    /// The plugin archive exceeds the size limit.
    pub(crate) fn plugin_zip_too_large(self) -> &'static str {
        match self {
            Self::ZhCn => "插件压缩包超出大小限制。",
            Self::EnUs => "The plugin archive exceeds the size limit.",
            Self::RuRu => "Архив плагина превышает ограничение по размеру.",
            Self::JaJp => "プラグインアーカイブがサイズ上限を超えています。",
        }
    }

    /// Writing the plugin download file failed.
    pub(crate) fn plugin_download_write_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("写入下载文件失败：{detail}"),
            Self::EnUs => format!("Failed to write the download file: {detail}"),
            Self::RuRu => format!("Не удалось записать файл загрузки: {detail}"),
            Self::JaJp => format!("ダウンロードファイルの書き込みに失敗しました：{detail}"),
        }
    }

    /// The downloaded plugin archive is empty.
    pub(crate) fn plugin_zip_empty(self) -> &'static str {
        match self {
            Self::ZhCn => "插件压缩包为空。",
            Self::EnUs => "The plugin archive is empty.",
            Self::RuRu => "Архив плагина пуст.",
            Self::JaJp => "プラグインアーカイブが空です。",
        }
    }

    /// The archive contains several plugin directories.
    pub(crate) fn plugin_zip_multiple_dirs(self) -> &'static str {
        match self {
            Self::ZhCn => "压缩包内包含多个插件目录，无法确定安装目标。",
            Self::EnUs => {
                "The archive contains multiple plugin directories, so the install target cannot be determined."
            }
            Self::RuRu => {
                "Архив содержит несколько каталогов плагинов, невозможно определить цель установки."
            }
            Self::JaJp => {
                "アーカイブに複数のプラグインディレクトリが含まれており、インストール対象を特定できません。"
            }
        }
    }

    // === Instance data management ============================================

    /// The instance data directory does not exist yet.
    pub(crate) fn instance_data_dir_missing(self) -> &'static str {
        match self {
            Self::ZhCn => "实例数据目录不存在，可以尝试先运行一次实例再管理数据。",
            Self::EnUs => {
                "The instance data directory does not exist; try running the instance once before managing its data."
            }
            Self::RuRu => {
                "Каталог данных экземпляра не существует; попробуйте сначала запустить экземпляр, затем управлять данными."
            }
            Self::JaJp => {
                "インスタンスのデータディレクトリが存在しません。先にインスタンスを一度実行してからデータを管理してください。"
            }
        }
    }

    /// A SQLite operation failed.
    pub(crate) fn db_operation_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("数据库操作失败：{detail}"),
            Self::EnUs => format!("The database operation failed: {detail}"),
            Self::RuRu => format!("Операция с базой данных завершилась ошибкой: {detail}"),
            Self::JaJp => format!("データベース操作に失敗しました：{detail}"),
        }
    }

    /// data_v4.db is missing; data management requires AstrBot v4+.
    pub(crate) fn data_v4_missing(self) -> &'static str {
        match self {
            Self::ZhCn => "未找到 data_v4.db，实例数据管理仅支持 AstrBot v4 及以上版本。",
            Self::EnUs => {
                "data_v4.db was not found; instance data management only supports AstrBot v4 and later."
            }
            Self::RuRu => {
                "Файл data_v4.db не найден; управление данными экземпляра поддерживает только AstrBot v4 и новее."
            }
            Self::JaJp => {
                "data_v4.db が見つかりません。インスタンスデータ管理は AstrBot v4 以降のみサポートしています。"
            }
        }
    }

    /// The database is missing a table data management needs.
    pub(crate) fn db_table_missing(self, table: &str) -> String {
        match self {
            Self::ZhCn => {
                format!("数据库缺少 {table} 表，请确认实例为 AstrBot v4 及以上版本。")
            }
            Self::EnUs => format!(
                "The database is missing the {table} table; make sure the instance runs AstrBot v4 or later."
            ),
            Self::RuRu => format!(
                "В базе данных отсутствует таблица {table}; убедитесь, что экземпляр работает на AstrBot v4 или новее."
            ),
            Self::JaJp => format!(
                "データベースに {table} テーブルがありません。インスタンスが AstrBot v4 以降であることを確認してください。"
            ),
        }
    }

    /// A persona upsert has an empty persona_id.
    pub(crate) fn persona_id_empty(self) -> &'static str {
        match self {
            Self::ZhCn => "persona_id 不能为空。",
            Self::EnUs => "persona_id cannot be empty.",
            Self::RuRu => "persona_id не может быть пустым.",
            Self::JaJp => "persona_id を空にすることはできません。",
        }
    }

    /// A cron job upsert has an empty job_id.
    pub(crate) fn job_id_empty(self) -> &'static str {
        match self {
            Self::ZhCn => "job_id 不能为空。",
            Self::EnUs => "job_id cannot be empty.",
            Self::RuRu => "job_id не может быть пустым.",
            Self::JaJp => "job_id を空にすることはできません。",
        }
    }

    /// A cron job upsert has an empty name.
    pub(crate) fn job_name_empty(self) -> &'static str {
        match self {
            Self::ZhCn => "任务名不能为空。",
            Self::EnUs => "The job name cannot be empty.",
            Self::RuRu => "Имя задачи не может быть пустым.",
            Self::JaJp => "タスク名を空にすることはできません。",
        }
    }

    /// A cron job upsert has an unsupported job type.
    pub(crate) fn job_type_unknown(self, kind: &str) -> String {
        match self {
            Self::ZhCn => format!("未知的任务类型：{kind}"),
            Self::EnUs => format!("Unknown job type: {kind}"),
            Self::RuRu => format!("Неизвестный тип задачи: {kind}"),
            Self::JaJp => format!("不明なタスクタイプ：{kind}"),
        }
    }

    /// A cron job payload is not a JSON object.
    pub(crate) fn job_payload_not_object(self) -> &'static str {
        match self {
            Self::ZhCn => "payload 必须是 JSON 对象。",
            Self::EnUs => "payload must be a JSON object.",
            Self::RuRu => "payload должен быть объектом JSON.",
            Self::JaJp => "payload は JSON オブジェクトである必要があります。",
        }
    }

    /// A required column is missing from a database table.
    pub(crate) fn db_column_missing(self, name: &str) -> String {
        match self {
            Self::ZhCn => {
                format!("数据库表缺少列 {name}，实例数据结构与当前版本不兼容。")
            }
            Self::EnUs => format!(
                "The database table is missing the column {name}; the instance data structure is incompatible with this version."
            ),
            Self::RuRu => format!(
                "В таблице базы данных отсутствует столбец {name}; структура данных экземпляра несовместима с этой версией."
            ),
            Self::JaJp => format!(
                "データベーステーブルに列 {name} がありません。インスタンスのデータ構造は現在のバージョンと互換性がありません。"
            ),
        }
    }

    /// A delete request carries an empty id.
    pub(crate) fn field_empty(self, key: &str) -> String {
        match self {
            Self::ZhCn => format!("要删除的 {key} 不能为空。"),
            Self::EnUs => format!("The {key} to delete cannot be empty."),
            Self::RuRu => format!("Удаляемый {key} не может быть пустым."),
            Self::JaJp => format!("削除する {key} を空にすることはできません。"),
        }
    }

    /// An upsert batch contains a duplicate id.
    pub(crate) fn duplicate_id(self, label: &str, id: &str) -> String {
        match self {
            Self::ZhCn => format!("存在重复的 {label}：{id}"),
            Self::EnUs => format!("Duplicate {label}: {id}"),
            Self::RuRu => format!("Дубликат {label}: {id}"),
            Self::JaJp => format!("重複した {label} があります：{id}"),
        }
    }

    /// Serializing a JSON cell failed.
    pub(crate) fn json_serialize_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("JSON 序列化失败：{detail}"),
            Self::EnUs => format!("JSON serialization failed: {detail}"),
            Self::RuRu => format!("Ошибка сериализации JSON: {detail}"),
            Self::JaJp => format!("JSON のシリアル化に失敗しました：{detail}"),
        }
    }

    /// The knowledge base id is invalid.
    pub(crate) fn kb_id_invalid(self, id: &str) -> String {
        match self {
            Self::ZhCn => format!("知识库 id 不合法：{id}"),
            Self::EnUs => format!("Invalid knowledge base id: {id}"),
            Self::RuRu => format!("Недопустимый id базы знаний: {id}"),
            Self::JaJp => format!("ナレッジベース id が無効です：{id}"),
        }
    }

    /// Deleting a knowledge base directory failed.
    pub(crate) fn kb_delete_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("删除知识库目录失败：{detail}"),
            Self::EnUs => format!("Failed to delete the knowledge base directory: {detail}"),
            Self::RuRu => format!("Не удалось удалить каталог базы знаний: {detail}"),
            Self::JaJp => format!("ナレッジベースディレクトリの削除に失敗しました：{detail}"),
        }
    }

    /// Reading the config directory failed.
    pub(crate) fn config_dir_read_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("读取配置目录失败：{detail}"),
            Self::EnUs => format!("Failed to read the configuration directory: {detail}"),
            Self::RuRu => format!("Не удалось прочитать каталог конфигурации: {detail}"),
            Self::JaJp => format!("設定ディレクトリの読み取りに失敗しました：{detail}"),
        }
    }

    /// The requested config file does not exist yet.
    pub(crate) fn config_file_missing(self, name: &str) -> String {
        match self {
            Self::ZhCn => format!("配置文件不存在：{name}"),
            Self::EnUs => format!("The configuration file does not exist: {name}"),
            Self::RuRu => format!("Файл конфигурации не существует: {name}"),
            Self::JaJp => format!("設定ファイルが存在しません：{name}"),
        }
    }

    /// Reading a config file failed.
    pub(crate) fn config_file_read_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("读取配置文件失败：{detail}"),
            Self::EnUs => format!("Failed to read the configuration file: {detail}"),
            Self::RuRu => format!("Не удалось прочитать файл конфигурации: {detail}"),
            Self::JaJp => format!("設定ファイルの読み取りに失敗しました：{detail}"),
        }
    }

    /// Creating the config directory failed.
    pub(crate) fn config_dir_create_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("创建配置目录失败：{detail}"),
            Self::EnUs => format!("Failed to create the configuration directory: {detail}"),
            Self::RuRu => format!("Не удалось создать каталог конфигурации: {detail}"),
            Self::JaJp => format!("設定ディレクトリの作成に失敗しました：{detail}"),
        }
    }

    /// Writing a config file failed.
    pub(crate) fn config_file_write_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("写入配置文件失败：{detail}"),
            Self::EnUs => format!("Failed to write the configuration file: {detail}"),
            Self::RuRu => format!("Не удалось записать файл конфигурации: {detail}"),
            Self::JaJp => format!("設定ファイルの書き込みに失敗しました：{detail}"),
        }
    }

    /// The config file name is not one of the addressable paths.
    pub(crate) fn config_file_name_invalid(self, name: &str) -> String {
        match self {
            Self::ZhCn => format!("配置文件名不合法：{name}"),
            Self::EnUs => format!("Invalid configuration file name: {name}"),
            Self::RuRu => format!("Недопустимое имя файла конфигурации: {name}"),
            Self::JaJp => format!("設定ファイル名が無効です：{name}"),
        }
    }

    /// The config file content is not valid JSON.
    pub(crate) fn json_parse_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("JSON 解析失败：{detail}"),
            Self::EnUs => format!("JSON parsing failed: {detail}"),
            Self::RuRu => format!("Ошибка разбора JSON: {detail}"),
            Self::JaJp => format!("JSON の解析に失敗しました：{detail}"),
        }
    }

    /// The config file content is not valid YAML.
    pub(crate) fn yaml_parse_failed(self, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("YAML 解析失败：{detail}"),
            Self::EnUs => format!("YAML parsing failed: {detail}"),
            Self::RuRu => format!("Ошибка разбора YAML: {detail}"),
            Self::JaJp => format!("YAML の解析に失敗しました：{detail}"),
        }
    }

    /// The copy targets include the source instance.
    pub(crate) fn copy_target_contains_source(self) -> &'static str {
        match self {
            Self::ZhCn => "目标实例不能包含源实例。",
            Self::EnUs => "The target instances cannot include the source instance.",
            Self::RuRu => "Целевые экземпляры не могут включать исходный экземпляр.",
            Self::JaJp => "対象インスタンスにソースインスタンスを含めることはできません。",
        }
    }

    /// The source instance has no persona with the requested id.
    pub(crate) fn persona_not_in_source(self, id: &str) -> String {
        match self {
            Self::ZhCn => format!("源实例不存在人格：{id}"),
            Self::EnUs => format!("The source instance has no persona: {id}"),
            Self::RuRu => format!("В исходном экземпляре нет персоны: {id}"),
            Self::JaJp => format!("ソースインスタンスにペルソナ {id} が存在しません"),
        }
    }

    /// The source instance has no cron job with the requested id.
    pub(crate) fn job_not_in_source(self, id: &str) -> String {
        match self {
            Self::ZhCn => format!("源实例不存在定时任务：{id}"),
            Self::EnUs => format!("The source instance has no scheduled job: {id}"),
            Self::RuRu => format!("В исходном экземпляре нет запланированной задачи: {id}"),
            Self::JaJp => format!("ソースインスタンスにスケジュールタスク {id} が存在しません"),
        }
    }

    // === OS notifications ====================================================

    /// Title of the resource threshold alert notification.
    pub(crate) fn notify_resource_alert_title(self) -> &'static str {
        match self {
            Self::ZhCn => "资源使用告警",
            Self::EnUs => "Resource Alert",
            Self::RuRu => "Предупреждение о ресурсах",
            Self::JaJp => "リソース使用の警告",
        }
    }

    /// Localized resource metric name used in alert notifications.
    pub(crate) fn notify_resource_metric(self, metric: &str) -> &'static str {
        match metric {
            "cpu" => "CPU",
            "memory" => match self {
                Self::ZhCn => "内存",
                Self::EnUs => "Memory",
                Self::RuRu => "Память",
                Self::JaJp => "メモリ",
            },
            "disk" => match self {
                Self::ZhCn => "磁盘",
                Self::EnUs => "Disk",
                Self::RuRu => "Диск",
                Self::JaJp => "ディスク",
            },
            _ => match self {
                Self::ZhCn => "资源",
                Self::EnUs => "Resource",
                Self::RuRu => "Ресурс",
                Self::JaJp => "リソース",
            },
        }
    }

    /// Body of the resource threshold alert notification; `value` and
    /// `threshold` arrive pre-formatted (percent or byte size).
    pub(crate) fn notify_resource_alert_body(
        self,
        instance: &str,
        metric: &str,
        value: &str,
        threshold: &str,
    ) -> String {
        match self {
            Self::ZhCn => format!("{instance}：{metric} 当前 {value}，阈值 {threshold}"),
            Self::EnUs => format!("{instance}: {metric} at {value} (threshold {threshold})"),
            Self::RuRu => format!("{instance}: {metric} — {value} (порог: {threshold})"),
            Self::JaJp => format!("{instance}：{metric} が {value}（しきい値 {threshold}）"),
        }
    }

    /// Title of the unexpected instance exit notification.
    pub(crate) fn notify_instance_exit_title(self) -> &'static str {
        match self {
            Self::ZhCn => "实例已意外退出",
            Self::EnUs => "Instance Exited Unexpectedly",
            Self::RuRu => "Экземпляр неожиданно завершился",
            Self::JaJp => "インスタンスが予期せず終了しました",
        }
    }

    /// Body of the unexpected exit notification; `detail` combines the exit
    /// reason (when safe to show) and the auto-restart status.
    pub(crate) fn notify_instance_exit_body(self, instance: &str, detail: &str) -> String {
        match self {
            Self::ZhCn => format!("{instance}：{detail}"),
            Self::EnUs => format!("{instance}: {detail}"),
            Self::RuRu => format!("{instance}: {detail}"),
            Self::JaJp => format!("{instance}：{detail}"),
        }
    }

    /// Auto-restart status appended to the exit notification body.
    pub(crate) fn notify_instance_exit_restarting(self, attempt: u32, max_retries: u32) -> String {
        match self {
            Self::ZhCn => format!("自动重启中（第 {attempt}/{max_retries} 次）"),
            Self::EnUs => format!("auto-restarting (attempt {attempt} of {max_retries})"),
            Self::RuRu => format!("автоматический перезапуск (попытка {attempt} из {max_retries})"),
            Self::JaJp => format!("自動再起動中（{attempt}/{max_retries} 回目）"),
        }
    }

    /// Auto-restart status when the retry budget is used up.
    pub(crate) fn notify_instance_exit_retries_exhausted(self) -> &'static str {
        match self {
            Self::ZhCn => "自动重启次数已用完",
            Self::EnUs => "auto-restart retries exhausted",
            Self::RuRu => "попытки автоматического перезапуска исчерпаны",
            Self::JaJp => "自動再起動の上限に達しました",
        }
    }

    /// Title of a finished task notification.
    pub(crate) fn notify_task_finished_title(
        self,
        kind: TaskKind,
        succeeded: bool,
    ) -> &'static str {
        match (self, kind, succeeded) {
            (Self::ZhCn, TaskKind::Download, true) => "下载完成",
            (Self::ZhCn, TaskKind::Download, false) => "下载失败",
            (Self::ZhCn, TaskKind::Deploy, true) => "部署完成",
            (Self::ZhCn, TaskKind::Deploy, false) => "部署失败",
            (Self::ZhCn, TaskKind::Backup, true) => "备份完成",
            (Self::ZhCn, TaskKind::Backup, false) => "备份失败",
            (Self::ZhCn, TaskKind::Repair, true) => "修复完成",
            (Self::ZhCn, TaskKind::Repair, false) => "修复失败",
            (Self::EnUs, TaskKind::Download, true) => "Download Completed",
            (Self::EnUs, TaskKind::Download, false) => "Download Failed",
            (Self::EnUs, TaskKind::Deploy, true) => "Deployment Completed",
            (Self::EnUs, TaskKind::Deploy, false) => "Deployment Failed",
            (Self::EnUs, TaskKind::Backup, true) => "Backup Completed",
            (Self::EnUs, TaskKind::Backup, false) => "Backup Failed",
            (Self::EnUs, TaskKind::Repair, true) => "Repair Completed",
            (Self::EnUs, TaskKind::Repair, false) => "Repair Failed",
            (Self::RuRu, TaskKind::Download, true) => "Загрузка завершена",
            (Self::RuRu, TaskKind::Download, false) => "Ошибка загрузки",
            (Self::RuRu, TaskKind::Deploy, true) => "Развёртывание завершено",
            (Self::RuRu, TaskKind::Deploy, false) => "Ошибка развёртывания",
            (Self::RuRu, TaskKind::Backup, true) => "Резервное копирование завершено",
            (Self::RuRu, TaskKind::Backup, false) => "Ошибка резервного копирования",
            (Self::RuRu, TaskKind::Repair, true) => "Восстановление завершено",
            (Self::RuRu, TaskKind::Repair, false) => "Ошибка восстановления",
            (Self::JaJp, TaskKind::Download, true) => "ダウンロード完了",
            (Self::JaJp, TaskKind::Download, false) => "ダウンロード失敗",
            (Self::JaJp, TaskKind::Deploy, true) => "デプロイ完了",
            (Self::JaJp, TaskKind::Deploy, false) => "デプロイ失敗",
            (Self::JaJp, TaskKind::Backup, true) => "バックアップ完了",
            (Self::JaJp, TaskKind::Backup, false) => "バックアップ失敗",
            (Self::JaJp, TaskKind::Repair, true) => "修復完了",
            (Self::JaJp, TaskKind::Repair, false) => "修復失敗",
        }
    }

    /// Title of a scheduled-job outcome notification.
    pub(crate) fn notify_scheduled_job_title(self, succeeded: bool) -> &'static str {
        match (self, succeeded) {
            (Self::ZhCn, true) => "定时任务完成",
            (Self::ZhCn, false) => "定时任务失败",
            (Self::EnUs, true) => "Scheduled Task Completed",
            (Self::EnUs, false) => "Scheduled Task Failed",
            (Self::RuRu, true) => "Запланированная задача выполнена",
            (Self::RuRu, false) => "Запланированная задача не выполнена",
            (Self::JaJp, true) => "スケジュールタスク完了",
            (Self::JaJp, false) => "スケジュールタスク失敗",
        }
    }

    /// Localized scheduled-job action label used in outcome notifications.
    pub(crate) fn notify_scheduled_action(self, action: ScheduledAction) -> &'static str {
        match (self, action) {
            (Self::ZhCn, ScheduledAction::StartInstance) => "启动实例",
            (Self::ZhCn, ScheduledAction::StopInstance) => "停止实例",
            (Self::ZhCn, ScheduledAction::Backup) => "备份",
            (Self::ZhCn, ScheduledAction::HotBackup) => "备份并重启",
            (Self::ZhCn, ScheduledAction::ClearCache) => "清理缓存",
            (Self::EnUs, ScheduledAction::StartInstance) => "Start instance",
            (Self::EnUs, ScheduledAction::StopInstance) => "Stop instance",
            (Self::EnUs, ScheduledAction::Backup) => "Backup",
            (Self::EnUs, ScheduledAction::HotBackup) => "Back up and restart",
            (Self::EnUs, ScheduledAction::ClearCache) => "Clear cache",
            (Self::RuRu, ScheduledAction::StartInstance) => "Запуск экземпляра",
            (Self::RuRu, ScheduledAction::StopInstance) => "Остановка экземпляра",
            (Self::RuRu, ScheduledAction::Backup) => "Резервное копирование",
            (Self::RuRu, ScheduledAction::HotBackup) => "Резервное копирование с перезапуском",
            (Self::RuRu, ScheduledAction::ClearCache) => "Очистка кэша",
            (Self::JaJp, ScheduledAction::StartInstance) => "インスタンスを起動",
            (Self::JaJp, ScheduledAction::StopInstance) => "インスタンスを停止",
            (Self::JaJp, ScheduledAction::Backup) => "バックアップ",
            (Self::JaJp, ScheduledAction::HotBackup) => "バックアップして再起動",
            (Self::JaJp, ScheduledAction::ClearCache) => "キャッシュをクリア",
        }
    }

    /// Body of a scheduled-job outcome notification.
    pub(crate) fn notify_scheduled_job_body(self, name: &str, action: &str) -> String {
        match self {
            Self::ZhCn => format!("{name}（{action}）"),
            Self::EnUs => format!("{name} ({action})"),
            Self::RuRu => format!("{name} ({action})"),
            Self::JaJp => format!("{name}（{action}）"),
        }
    }

    /// Title of the launcher update notification.
    pub(crate) fn notify_update_available_title(self) -> &'static str {
        match self {
            Self::ZhCn => "发现新版本",
            Self::EnUs => "Update Available",
            Self::RuRu => "Доступно обновление",
            Self::JaJp => "新しいバージョンが利用可能です",
        }
    }

    /// Body of the launcher update notification.
    pub(crate) fn notify_update_available_body(self, version: &str) -> String {
        match self {
            Self::ZhCn => format!("AstrBot Go {version} 已可用"),
            Self::EnUs => format!("AstrBot Go {version} is available"),
            Self::RuRu => format!("Доступна версия AstrBot Go {version}"),
            Self::JaJp => format!("AstrBot Go {version} が利用可能です"),
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn locale_tags_match_language_prefixes() {
        assert_eq!(Locale::from_tag("zh-CN"), Some(Locale::ZhCn));
        assert_eq!(Locale::from_tag("zh-Hant"), Some(Locale::ZhCn));
        assert_eq!(Locale::from_tag("en-GB"), Some(Locale::EnUs));
        assert_eq!(Locale::from_tag("ru-RU"), Some(Locale::RuRu));
        assert_eq!(Locale::from_tag("ja-JP"), Some(Locale::JaJp));
        assert_eq!(Locale::from_tag("de-DE"), None);
    }

    #[test]
    fn error_catalog_covers_every_locale() {
        assert_eq!(Locale::ZhCn.download_empty(), "下载文件为空");
        assert_eq!(
            Locale::EnUs.download_empty(),
            "The downloaded file is empty"
        );
        assert_eq!(Locale::RuRu.download_empty(), "Скачанный файл пуст");
        assert_eq!(
            Locale::JaJp.download_empty(),
            "ダウンロードファイルが空です"
        );
    }

    #[test]
    fn parameterized_errors_keep_the_detail_in_every_locale() {
        assert_eq!(
            Locale::ZhCn.proxy_address_invalid_with("boom"),
            "代理地址无效：boom"
        );
        assert_eq!(
            Locale::EnUs.proxy_address_invalid_with("boom"),
            "The proxy address is invalid: boom"
        );
        assert_eq!(
            Locale::RuRu.proxy_address_invalid_with("boom"),
            "Недействительный адрес прокси: boom"
        );
        assert_eq!(
            Locale::JaJp.proxy_address_invalid_with("boom"),
            "プロキシアドレスが無効です：boom"
        );
    }

    #[test]
    fn corrupted_backup_placeholder_matches_the_frontend_names() {
        assert_eq!(Locale::ZhCn.backup_corrupted_placeholder(), "（损坏备份）");
        assert_eq!(
            Locale::EnUs.backup_corrupted_placeholder(),
            "(Corrupted backup)"
        );
    }
}
