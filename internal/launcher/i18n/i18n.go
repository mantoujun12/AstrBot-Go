// Package i18n localizes backend diagnostics that travel inside the
// frontend error envelope. Only the messages used by the ported backend
// modules live here; user-facing UI copy stays in the frontend locale
// files. Message strings match the previous Rust backend verbatim so
// translated error text is unchanged.
package i18n

import (
	"fmt"
	"strings"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
)

// Locale identifies a supported backend language.
type Locale string

const (
	ZhCn Locale = "zh-CN"
	EnUs Locale = "en-US"
	RuRu Locale = "ru-RU"
	JaJp Locale = "ja-JP"
)

// defaultLocale mirrors the previous backend's Locale default.
const defaultLocale = ZhCn

// detectFn is the seam for the OS locale lookup; tests override it.
var detectFn = detect

// Current resolves the active locale from the stored language preference,
// falling back to the OS locale and then the default.
func Current() Locale {
	stored, err := config.LoadConfig()
	if err != nil {
		return defaultLocale
	}
	return Resolve(stored.LanguagePreference)
}

// Resolve maps a language preference to its locale.
func Resolve(preference config.LanguagePreference) Locale {
	switch preference {
	case config.LanguageZhCN:
		return ZhCn
	case config.LanguageEnUS:
		return EnUs
	case config.LanguageRuRU:
		return RuRu
	case config.LanguageJaJP:
		return JaJp
	default:
		return detectFn()
	}
}

// HTTPClientBuildFailed reports that building the HTTP client failed.
func (l Locale) HTTPClientBuildFailed(detail string) string {
	switch l {
	case ZhCn:
		return "创建网络客户端失败：" + detail
	case RuRu:
		return "Не удалось создать сетевой клиент: " + detail
	case JaJp:
		return "ネットワーククライアントの作成に失敗しました：" + detail
	default:
		return "Failed to create the HTTP client: " + detail
	}
}

// ProbeTargetInvalid reports that a connectivity probe URL could not be parsed.
func (l Locale) ProbeTargetInvalid(detail string) string {
	switch l {
	case ZhCn:
		return "探测目标地址无效：" + detail
	case RuRu:
		return "Недействительный адрес цели проверки: " + detail
	case JaJp:
		return "プローブ対象のアドレスが無効です：" + detail
	default:
		return "The probe target address is invalid: " + detail
	}
}

// ProbeSchemeUnsupported reports a non-HTTP probe scheme.
func (l Locale) ProbeSchemeUnsupported() string {
	switch l {
	case ZhCn:
		return "仅支持 HTTP 或 HTTPS 探测目标"
	case RuRu:
		return "Поддерживаются только цели проверки HTTP или HTTPS"
	case JaJp:
		return "HTTP または HTTPS のプローブ対象のみサポートしています"
	default:
		return "Only HTTP or HTTPS probe targets are supported"
	}
}

// ProbeHostMissing reports a probe URL without a host name.
func (l Locale) ProbeHostMissing() string {
	switch l {
	case ZhCn:
		return "探测目标缺少主机名"
	case RuRu:
		return "В адресе цели проверки отсутствует имя хоста"
	case JaJp:
		return "プローブ対象にホスト名がありません"
	default:
		return "The probe target is missing a host name"
	}
}

// ProbeTargetDenied reports a probe target on a local or internal address.
func (l Locale) ProbeTargetDenied() string {
	switch l {
	case ZhCn:
		return "探测目标地址不被允许"
	case RuRu:
		return "Адрес цели проверки не разрешён"
	case JaJp:
		return "プローブ対象のアドレスは許可されていません"
	default:
		return "The probe target address is not allowed"
	}
}

// ProbeResolveFailed reports that DNS resolution for a probe target failed.
func (l Locale) ProbeResolveFailed(detail string) string {
	switch l {
	case ZhCn:
		return "解析探测目标失败：" + detail
	case RuRu:
		return "Не удалось разрешить адрес цели проверки: " + detail
	case JaJp:
		return "プローブ対象の解決に失敗しました：" + detail
	default:
		return "Failed to resolve the probe target: " + detail
	}
}

// ProbeUnresolvable reports that DNS resolution returned no addresses.
func (l Locale) ProbeUnresolvable() string {
	switch l {
	case ZhCn:
		return "无法解析探测目标地址"
	case RuRu:
		return "Не удалось определить адрес цели проверки"
	case JaJp:
		return "プローブ対象のアドレスを解決できません"
	default:
		return "The probe target address could not be resolved"
	}
}

// ProbeRedirectInvalid reports a redirect Location header that could not
// be resolved.
func (l Locale) ProbeRedirectInvalid() string {
	switch l {
	case ZhCn:
		return "重定向目标无效"
	case RuRu:
		return "Недействительная цель перенаправления"
	case JaJp:
		return "リダイレクト先が無効です"
	default:
		return "The redirect target is invalid"
	}
}

// ProbeTooManyRedirects reports that a probe followed too many redirects.
func (l Locale) ProbeTooManyRedirects() string {
	switch l {
	case ZhCn:
		return "探测目标重定向次数过多"
	case RuRu:
		return "Слишком много перенаправлений у цели проверки"
	case JaJp:
		return "プローブ対象のリダイレクトが多すぎます"
	default:
		return "Too many redirects for the probe target"
	}
}

// ProxyAddressInvalid reports an invalid configured proxy address.
func (l Locale) ProxyAddressInvalid() string {
	switch l {
	case ZhCn:
		return "代理地址无效"
	case RuRu:
		return "Недействительный адрес прокси"
	case JaJp:
		return "プロキシアドレスが無効です"
	default:
		return "The proxy address is invalid"
	}
}

// ProxyAddressInvalidWith reports an invalid configured proxy address with
// the parser's detail.
func (l Locale) ProxyAddressInvalidWith(detail string) string {
	switch l {
	case ZhCn:
		return "代理地址无效：" + detail
	case RuRu:
		return "Недействительный адрес прокси: " + detail
	case JaJp:
		return "プロキシアドレスが無効です：" + detail
	default:
		return "The proxy address is invalid: " + detail
	}
}

// ProxySchemeUnsupported lists the supported proxy URL schemes.
func (l Locale) ProxySchemeUnsupported() string {
	switch l {
	case ZhCn:
		return "代理地址仅支持 http/https/socks/socks4/socks4a/socks5/socks5h 协议"
	case RuRu:
		return "Адрес прокси поддерживает только схемы http/https/socks/socks4/socks4a/socks5/socks5h"
	case JaJp:
		return "プロキシアドレスは http/https/socks/socks4/socks4a/socks5/socks5h スキームのみサポートしています"
	default:
		return "The proxy address only supports the http/https/socks/socks4/socks4a/socks5/socks5h schemes"
	}
}

// ProxyTestFailed reports that both connectivity test URLs failed through
// the configured proxy.
func (l Locale) ProxyTestFailed() string {
	switch l {
	case ZhCn:
		return "代理配置错误，无法连接 cloudflare.com 或 baidu.com"
	case RuRu:
		return "Ошибка конфигурации прокси: не удаётся подключиться к cloudflare.com или baidu.com"
	case JaJp:
		return "プロキシ設定に問題があり、cloudflare.com または baidu.com に接続できません"
	default:
		return "The proxy configuration is broken; cannot reach cloudflare.com or baidu.com"
	}
}

// UVRequiredForDeps reports that enabling uv-based dependency installs
// requires the uv component.
func (l Locale) UVRequiredForDeps() string {
	switch l {
	case ZhCn:
		return "uv 组件未安装，无法启用 uv 安装依赖"
	case RuRu:
		return "Компонент uv не установлен, поэтому нельзя включить установку зависимостей через uv"
	case JaJp:
		return "uv コンポーネントがインストールされていないため、uv による依存関係のインストールを有効にできません"
	default:
		return "The uv component is not installed, so uv cannot be enabled for dependency installation"
	}
}

// DataDirEmpty reports that the data directory path is empty.
func (l Locale) DataDirEmpty() string {
	switch l {
	case ZhCn:
		return "数据目录不能为空"
	case RuRu:
		return "Каталог данных не может быть пустым"
	case JaJp:
		return "データディレクトリを空にすることはできません"
	default:
		return "The data directory cannot be empty"
	}
}

// DataDirNotAbsolute reports that the data directory path is not absolute.
func (l Locale) DataDirNotAbsolute() string {
	switch l {
	case ZhCn:
		return "数据目录必须是绝对路径"
	case RuRu:
		return "Каталог данных должен быть абсолютным путём"
	case JaJp:
		return "データディレクトリは絶対パスである必要があります"
	default:
		return "The data directory must be an absolute path"
	}
}

// DataDirIsFile reports that the chosen data directory exists as a file.
func (l Locale) DataDirIsFile() string {
	switch l {
	case ZhCn:
		return "目标路径已存在且是一个文件，请选择一个文件夹"
	case RuRu:
		return "Целевой путь уже существует и является файлом; выберите папку"
	case JaJp:
		return "対象パスは既に存在しファイルです。フォルダーを選択してください"
	default:
		return "The target path already exists and is a file; choose a folder"
	}
}

// ConfigDirUnknown reports that the OS config directory could not be found.
func (l Locale) ConfigDirUnknown() string {
	switch l {
	case ZhCn:
		return "无法确定应用配置目录，请检查操作系统环境后重试"
	case RuRu:
		return "Не удалось определить каталог конфигурации приложения; проверьте окружение ОС и повторите попытку"
	case JaJp:
		return "アプリの設定ディレクトリを特定できません。OS 環境を確認してから再試行してください"
	default:
		return "The app config directory could not be determined; check the OS environment and try again"
	}
}

// DataDirChangeRunning reports that running instances block changing the
// data directory.
func (l Locale) DataDirChangeRunning() string {
	switch l {
	case ZhCn:
		return "请先停止所有运行中的实例，再更改数据目录"
	case RuRu:
		return "Остановите все запущенные экземпляры перед сменой каталога данных"
	case JaJp:
		return "データディレクトリを変更する前に、実行中のすべてのインスタンスを停止してください"
	default:
		return "Stop all running instances before changing the data directory"
	}
}

// DataDirUnchanged reports that the new data directory equals the current one.
func (l Locale) DataDirUnchanged() string {
	switch l {
	case ZhCn:
		return "新数据目录与当前数据目录相同"
	case RuRu:
		return "Новый каталог данных совпадает с текущим"
	case JaJp:
		return "新しいデータディレクトリは現在のものと同じです"
	default:
		return "The new data directory is the same as the current one"
	}
}

// FolderNotFound reports that the folder to open does not exist.
func (l Locale) FolderNotFound() string {
	switch l {
	case ZhCn:
		return "目标文件夹不存在"
	case RuRu:
		return "Целевая папка не существует"
	case JaJp:
		return "対象フォルダーが存在しません"
	default:
		return "The target folder does not exist"
	}
}

// FolderOutsideDataDir reports that only folders inside the data directory
// may be opened.
func (l Locale) FolderOutsideDataDir() string {
	switch l {
	case ZhCn:
		return "只能打开数据目录内的文件夹"
	case RuRu:
		return "Можно открывать только папки внутри каталога данных"
	case JaJp:
		return "データディレクトリ内のフォルダーのみ開けます"
	default:
		return "Only folders inside the data directory can be opened"
	}
}

// InstanceCoreMissing reports that an instance's core folder is absent.
func (l Locale) InstanceCoreMissing() string {
	switch l {
	case ZhCn:
		return "实例 core 文件夹不存在，可以尝试先运行一次实例后再打开。"
	case RuRu:
		return "Папка core экземпляра не существует; попробуйте сначала запустить экземпляр, затем открыть её."
	case JaJp:
		return "インスタンスの core フォルダーが存在しません。先にインスタンスを一度実行してから開いてください。"
	default:
		return "The instance core folder does not exist; try running the instance once before opening it."
	}
}

// DownloadInvalidZip reports that the downloaded zip failed validation.
func (l Locale) DownloadInvalidZip(detail string) string {
	switch l {
	case ZhCn:
		return fmt.Sprintf("下载的 Zip 压缩包无效或已损坏：%s", detail)
	case RuRu:
		return fmt.Sprintf("Скачанный Zip-архив недействителен или повреждён: %s", detail)
	case JaJp:
		return fmt.Sprintf("ダウンロードした Zip アーカイブが無効または破損しています：%s", detail)
	default:
		return fmt.Sprintf("The downloaded Zip archive is invalid or corrupted: %s", detail)
	}
}

// DownloadInvalidTarGz reports that the downloaded tar.gz failed validation.
func (l Locale) DownloadInvalidTarGz(detail string) string {
	switch l {
	case ZhCn:
		return fmt.Sprintf("下载的 Tar.gz 压缩包无效或已损坏：%s", detail)
	case RuRu:
		return fmt.Sprintf("Скачанный Tar.gz-архив недействителен или повреждён: %s", detail)
	case JaJp:
		return fmt.Sprintf("ダウンロードした Tar.gz アーカイブが無効または破損しています：%s", detail)
	default:
		return fmt.Sprintf("The downloaded Tar.gz archive is invalid or corrupted: %s", detail)
	}
}

// DownloadVerifyTaskFailed reports that verification of a download failed.
func (l Locale) DownloadVerifyTaskFailed(detail string) string {
	switch l {
	case ZhCn:
		return "下载文件校验任务失败：" + detail
	case RuRu:
		return "Не удалось выполнить проверку скачанного файла: " + detail
	case JaJp:
		return "ダウンロードファイルの検証タスクに失敗しました：" + detail
	default:
		return "The download verification task failed: " + detail
	}
}

// DownloadNoURLs reports that no download URL is available.
func (l Locale) DownloadNoURLs() string {
	switch l {
	case ZhCn:
		return "没有可用的下载地址"
	case RuRu:
		return "Нет доступных адресов для скачивания"
	case JaJp:
		return "利用可能なダウンロード URL がありません"
	default:
		return "No download URL is available"
	}
}

// DownloadFileInfoFailed reports that downloaded file metadata could not be
// read.
func (l Locale) DownloadFileInfoFailed(detail string) string {
	switch l {
	case ZhCn:
		return "无法读取下载文件信息：" + detail
	case RuRu:
		return "Не удалось прочитать сведения о скачанном файле: " + detail
	case JaJp:
		return "ダウンロードファイルの情報を読み取れません：" + detail
	default:
		return "Failed to read the downloaded file information: " + detail
	}
}

// DownloadIncomplete reports a mismatch between written and on-disk bytes.
func (l Locale) DownloadIncomplete(written, actual uint64) string {
	switch l {
	case ZhCn:
		return fmt.Sprintf("下载文件写入不完整：记录 %d 字节，实际 %d 字节", written, actual)
	case RuRu:
		return fmt.Sprintf("Файл записан не полностью: записано %d байт, фактически %d байт", written, actual)
	case JaJp:
		return fmt.Sprintf("ダウンロードファイルの書き込みが不完全です：記録 %d バイト、実際 %d バイト", written, actual)
	default:
		return fmt.Sprintf("The download was incomplete: %d bytes recorded, %d bytes on disk", written, actual)
	}
}

// DownloadSizeMismatch reports that the download size differs from the
// server declaration.
func (l Locale) DownloadSizeMismatch(expected, actual uint64) string {
	switch l {
	case ZhCn:
		return fmt.Sprintf("下载文件大小与服务器声明不一致：期望 %d 字节，实际 %d 字节", expected, actual)
	case RuRu:
		return fmt.Sprintf("Размер файла не совпадает с заявленным сервером: ожидалось %d байт, фактически %d байт", expected, actual)
	case JaJp:
		return fmt.Sprintf("ダウンロードファイルのサイズがサーバーの宣言と一致しません：期待 %d バイト、実際 %d バイト", expected, actual)
	default:
		return fmt.Sprintf("The download size does not match the server declaration: expected %d bytes, got %d bytes", expected, actual)
	}
}

// DownloadEmpty reports an empty downloaded file.
func (l Locale) DownloadEmpty() string {
	switch l {
	case ZhCn:
		return "下载文件为空"
	case RuRu:
		return "Скачанный файл пуст"
	case JaJp:
		return "ダウンロードファイルが空です"
	default:
		return "The downloaded file is empty"
	}
}

// UVNotInstalled reports that the uv component is not installed.
func (l Locale) UVNotInstalled() string {
	switch l {
	case ZhCn:
		return "uv 组件未安装"
	case RuRu:
		return "Компонент uv не установлен"
	case JaJp:
		return "uv コンポーネントがインストールされていません"
	default:
		return "The uv component is not installed"
	}
}

// UVCacheRunFailed reports that the uv cache cleanup process failed to start.
func (l Locale) UVCacheRunFailed(detail string) string {
	switch l {
	case ZhCn:
		return "无法运行 uv 缓存清理：" + detail
	case RuRu:
		return "Не удалось запустить очистку кэша uv: " + detail
	case JaJp:
		return "uv キャッシュのクリーンアップを実行できません：" + detail
	default:
		return "Failed to run uv cache cleaning: " + detail
	}
}

// UVCacheCleanFailed reports that the uv cache cleanup exited with an error.
func (l Locale) UVCacheCleanFailed(status, detail string) string {
	switch l {
	case ZhCn:
		return fmt.Sprintf("uv 缓存清理失败（%s）：%s", status, detail)
	case RuRu:
		return fmt.Sprintf("Очистка кэша uv завершилась ошибкой (%s): %s", status, detail)
	case JaJp:
		return fmt.Sprintf("uv キャッシュのクリーンアップに失敗しました（%s）：%s", status, detail)
	default:
		return fmt.Sprintf("uv cache cleaning failed (%s): %s", status, detail)
	}
}

// BackupCorruptedPlaceholder is the instance name placeholder shown for a
// backup whose metadata cannot be read.
func (l Locale) BackupCorruptedPlaceholder() string {
	switch l {
	case ZhCn:
		return "（损坏备份）"
	case RuRu:
		return "(повреждённая резервная копия)"
	case JaJp:
		return "（破損したバックアップ）"
	default:
		return "(Corrupted backup)"
	}
}

// TaskCancelled reports that a task was cancelled by the user.
func (l Locale) TaskCancelled() string {
	switch l {
	case ZhCn:
		return "任务已取消"
	case RuRu:
		return "Задача отменена"
	case JaJp:
		return "タスクはキャンセルされました"
	default:
		return "The task was cancelled"
	}
}

// TaskAlreadyActive reports that a task with the same target is active.
func (l Locale) TaskAlreadyActive() string {
	switch l {
	case ZhCn:
		return "该任务已在进行中"
	case RuRu:
		return "Эта задача уже выполняется"
	case JaJp:
		return "このタスクはすでに実行中です"
	default:
		return "This task is already in progress"
	}
}

// TaskNotFound reports that a task id was not found.
func (l Locale) TaskNotFound() string {
	switch l {
	case ZhCn:
		return "任务不存在"
	case RuRu:
		return "Задача не существует"
	case JaJp:
		return "タスクが存在しません"
	default:
		return "The task does not exist"
	}
}

// TaskStillRunning reports that an active task cannot be removed.
func (l Locale) TaskStillRunning() string {
	switch l {
	case ZhCn:
		return "任务仍在运行"
	case RuRu:
		return "Задача всё ещё выполняется"
	case JaJp:
		return "タスクはまだ実行中です"
	default:
		return "The task is still running"
	}
}

// TaskNotRunning reports that no active task runtime exists for the id.
func (l Locale) TaskNotRunning() string {
	switch l {
	case ZhCn:
		return "没有正在运行的任务"
	case RuRu:
		return "Нет выполняющихся задач"
	case JaJp:
		return "実行中のタスクはありません"
	default:
		return "No task is running"
	}
}

// TaskNotCancellable reports that the task does not support cancellation.
func (l Locale) TaskNotCancellable() string {
	switch l {
	case ZhCn:
		return "该任务不支持取消"
	case RuRu:
		return "Эту задачу нельзя отменить"
	case JaJp:
		return "このタスクはキャンセルできません"
	default:
		return "This task cannot be cancelled"
	}
}

// TaskNotPausable reports that the task does not support pausing.
func (l Locale) TaskNotPausable() string {
	switch l {
	case ZhCn:
		return "该任务不支持暂停"
	case RuRu:
		return "Эту задачу нельзя приостановить"
	case JaJp:
		return "このタスクは一時停止できません"
	default:
		return "This task cannot be paused"
	}
}

// TaskPauseNotRunning reports that only a running task can be paused.
func (l Locale) TaskPauseNotRunning() string {
	switch l {
	case ZhCn:
		return "只有运行中的任务可以暂停"
	case RuRu:
		return "Приостановить можно только выполняющуюся задачу"
	case JaJp:
		return "実行中のタスクのみ一時停止できます"
	default:
		return "Only a running task can be paused"
	}
}

// TaskResumeNotPaused reports that only a paused task can be resumed.
func (l Locale) TaskResumeNotPaused() string {
	switch l {
	case ZhCn:
		return "只有已暂停的任务可以继续"
	case RuRu:
		return "Возобновить можно только приостановленную задачу"
	case JaJp:
		return "一時停止中のタスクのみ再開できます"
	default:
		return "Only a paused task can be resumed"
	}
}

// BackupSafetyNote is recorded on the automatic pre-restore safety backup.
func (l Locale) BackupSafetyNote(name string) string {
	switch l {
	case ZhCn:
		return "恢复前安全备份：" + name + "。"
	case RuRu:
		return "Страховочная копия перед восстановлением: " + name + "."
	case JaJp:
		return "復元前のセーフティバックアップ：" + name + "。"
	default:
		return "Pre-restore safety backup: " + name + "."
	}
}

// BackupSafetyNoteNone is recorded when no safety backup was needed.
func (l Locale) BackupSafetyNoteNone() string {
	switch l {
	case ZhCn:
		return "实例原本没有数据目录，未创建恢复前安全备份。"
	case RuRu:
		return "У экземпляра не было каталога данных, поэтому страховочная копия перед восстановлением не создавалась."
	case JaJp:
		return "インスタンスにデータディレクトリがなかったため、復元前のセーフティバックアップは作成されませんでした。"
	default:
		return "The instance had no data directory, so no pre-restore safety backup was created."
	}
}

// BackupDataRootNotDir reports a staged data root that is not a directory.
func (l Locale) BackupDataRootNotDir() string {
	switch l {
	case ZhCn:
		return "备份的 data 根路径不是普通目录，已拒绝恢复"
	case RuRu:
		return "Корень data в резервной копии не является обычным каталогом; восстановление отклонено"
	case JaJp:
		return "バックアップの data ルートが通常のディレクトリではないため、復元を拒否しました"
	default:
		return "The backup's data root is not a regular directory; restore was refused"
	}
}

// BackupSafetyFailed reports a failed pre-restore safety backup.
func (l Locale) BackupSafetyFailed(detail string) string {
	switch l {
	case ZhCn:
		return "恢复前安全备份失败，已中止恢复：" + detail
	case RuRu:
		return "Не удалось создать страховочную копию перед восстановлением, восстановление прервано: " + detail
	case JaJp:
		return "復元前のセーフティバックアップに失敗したため、復元を中止しました：" + detail
	default:
		return "The pre-restore safety backup failed, so the restore was aborted: " + detail
	}
}

// BackupVersionUpdateFailedRolledBack reports version update failure with rollback.
func (l Locale) BackupVersionUpdateFailedRolledBack(detail, note string) string {
	switch l {
	case ZhCn:
		return "恢复后更新实例版本失败，已回滚数据：" + detail + "。" + note
	case RuRu:
		return "Не удалось обновить версию экземпляра после восстановления; данные откачены: " + detail + ". " + note
	case JaJp:
		return "復元後のインスタンスバージョン更新に失敗したため、データをロールバックしました：" + detail + "。" + note
	default:
		return "Updating the instance version after the restore failed; the data was rolled back: " + detail + ". " + note
	}
}

// BackupVersionUpdateFailedRollbackFailed reports both restore update errors.
func (l Locale) BackupVersionUpdateFailedRollbackFailed(detail, rollback, note string) string {
	switch l {
	case ZhCn:
		return "恢复后更新实例版本失败（" + detail + "），且回滚数据失败（" + rollback + "）。" + note
	case RuRu:
		return "Не удалось обновить версию экземпляра после восстановления (" + detail + "), и откат данных также не удался (" + rollback + "). " + note
	case JaJp:
		return "復元後のインスタンスバージョン更新に失敗し（" + detail + "）、データのロールバックにも失敗しました（" + rollback + "）。" + note
	default:
		return "Updating the instance version after the restore failed (" + detail + "), and rolling the data back also failed (" + rollback + "). " + note
	}
}

// BackupInstanceMismatch reports a backup for a different instance.
func (l Locale) BackupInstanceMismatch() string {
	switch l {
	case ZhCn:
		return "备份与目标实例不匹配，已中止恢复"
	case RuRu:
		return "Резервная копия не соответствует целевому экземпляру; восстановление прервано"
	case JaJp:
		return "バックアップが対象インスタンスと一致しないため、復元を中止しました"
	default:
		return "The backup does not match the target instance; restore was aborted"
	}
}

// PendingAutoBackupStart reports an unfinished upgrade backup blocking start.
func (l Locale) PendingAutoBackupStart(filename, path string) string {
	switch l {
	case ZhCn:
		return "检测到未处理的自动备份 " + filename + "（" + path + "）。这通常表示上次升降级的数据还原失败。请先在“备份管理”中手动恢复该备份并确认数据，再启动实例。"
	case RuRu:
		return "Обнаружена необработанная автоматическая резервная копия " + filename + " (" + path + "). Обычно это означает, что восстановление данных при прошлой смене версии не удалось. Сначала восстановите эту копию вручную в разделе «Управление резервными копиями» и проверьте данные, затем запускайте экземпляр."
	case JaJp:
		return "未処理の自動バックアップ " + filename + "（" + path + "）が検出されました。通常、前回のバージョン変更でのデータ復元に失敗したことを意味します。「バックアップ管理」でこのバックアップを手動で復元してデータを確認してから、インスタンスを起動してください。"
	default:
		return "An unhandled automatic backup " + filename + " (" + path + ") was detected. This usually means the data restore of the last version change failed. Restore this backup manually in \"Backup Management\" and verify the data before starting the instance."
	}
}

// PendingAutoBackupUpdate reports an unfinished upgrade backup blocking update.
func (l Locale) PendingAutoBackupUpdate(filename, path string) string {
	switch l {
	case ZhCn:
		return "检测到未处理的自动备份 " + filename + "（" + path + "）。这通常表示上次升降级的数据还原失败。请先在“备份管理”中手动恢复该备份并确认数据，再继续升降级。"
	case RuRu:
		return "Обнаружена необработанная автоматическая резервная копия " + filename + " (" + path + "). Обычно это означает, что восстановление данных при прошлой смене версии не удалось. Сначала восстановите эту копию вручную в разделе «Управление резервными копиями» и проверьте данные, затем продолжайте смену версии."
	case JaJp:
		return "未処理の自動バックアップ " + filename + "（" + path + "）が検出されました。通常、前回のバージョン変更でのデータ復元に失敗したことを意味します。「バックアップ管理」でこのバックアップを手動で復元してデータを確認してから、バージョン変更を続行してください。"
	default:
		return "An unhandled automatic backup " + filename + " (" + path + ") was detected. This usually means the data restore of the last version change failed. Restore this backup manually in \"Backup Management\" and verify the data before continuing the version change."
	}
}

// HotBackupRestartFailed reports a created backup with restart failure.
func (l Locale) HotBackupRestartFailed(detail string) string {
	switch l {
	case ZhCn:
		return "备份已创建，但重启实例失败：" + detail
	case RuRu:
		return "Резервная копия создана, но не удалось перезапустить экземпляр: " + detail
	case JaJp:
		return "バックアップは作成されましたが、インスタンスの再起動に失敗しました：" + detail
	default:
		return "The backup was created, but restarting the instance failed: " + detail
	}
}

// HotBackupFailedAndRestartFailed reports both hot-backup failures.
func (l Locale) HotBackupFailedAndRestartFailed(backupError, restartError string) string {
	switch l {
	case ZhCn:
		return "备份失败：" + backupError + "；随后重启实例也失败：" + restartError
	case RuRu:
		return "Резервное копирование не удалось: " + backupError + "; последующий перезапуск экземпляра также не удался: " + restartError
	case JaJp:
		return "バックアップに失敗しました：" + backupError + "。その後のインスタンス再起動にも失敗しました：" + restartError
	default:
		return "The backup failed: " + backupError + "; restarting the instance afterwards also failed: " + restartError
	}
}

// AutoBackupRestoreFailed reports a failed automatic backup restore after a
// version change.
func (l Locale) AutoBackupRestoreFailed(path, detail string) string {
	switch l {
	case ZhCn:
		return "自动备份还原失败，已保留备份 " + path + "。请在“备份管理”中手动恢复该备份并确认数据。原始错误：" + detail
	case RuRu:
		return "Не удалось восстановить автоматическую резервную копию; копия сохранена по пути " + path + ". Восстановите её вручную в разделе «Управление резервными копиями» и проверьте данные. Исходная ошибка: " + detail
	case JaJp:
		return "自動バックアップの復元に失敗しました。バックアップは " + path + " に保持されています。「バックアップ管理」で手動で復元してデータを確認してください。元のエラー：" + detail
	default:
		return "Restoring the automatic backup failed; the backup was kept at " + path + ". Restore it manually in \"Backup Management\" and verify the data. Original error: " + detail
	}
}

// CheckLockMissingInstance reports a lock check without an instance id.
func (l Locale) CheckLockMissingInstance() string {
	switch l {
	case ZhCn:
		return "check_lock 缺少 instance_id"
	case RuRu:
		return "В check_lock отсутствует instance_id"
	case JaJp:
		return "check_lock に instance_id がありません"
	default:
		return "check_lock is missing instance_id"
	}
}

// CheckLockMissingBackup reports a lock check without a backup path.
func (l Locale) CheckLockMissingBackup() string {
	switch l {
	case ZhCn:
		return "check_lock 缺少 backup_path"
	case RuRu:
		return "В check_lock отсутствует backup_path"
	case JaJp:
		return "check_lock に backup_path がありません"
	default:
		return "check_lock is missing backup_path"
	}
}

// LockTargetLocked reports files held by another process.
func (l Locale) LockTargetLocked() string {
	switch l {
	case ZhCn:
		return "目标路径被占用，请关闭相关进程后重试"
	case RuRu:
		return "Целевой путь занят; закройте связанные процессы и повторите попытку"
	case JaJp:
		return "対象パスが占有されています。関連プロセスを閉じてから再試行してください"
	default:
		return "The target path is locked; close the related processes and try again"
	}
}

// LockCheckMaxSessions reports Restart Manager session exhaustion.
func (l Locale) LockCheckMaxSessions() string {
	switch l {
	case ZhCn:
		return "系统 Restart Manager 会话数已达上限，无法检测占用状态"
	case RuRu:
		return "Достигнут предел сеансов Restart Manager; не удаётся проверить состояние блокировки"
	case JaJp:
		return "システムの Restart Manager セッション数が上限に達したため、占有状態を検出できません"
	default:
		return "The system Restart Manager session limit was reached; lock state cannot be checked"
	}
}

// LockCheckFailed reports a failed lock state query.
func (l Locale) LockCheckFailed() string {
	switch l {
	case ZhCn:
		return "目标路径占用状态检测失败"
	case RuRu:
		return "Не удалось проверить, заблокирован ли целевой путь"
	case JaJp:
		return "対象パスの占有状態の検出に失敗しました"
	default:
		return "Failed to check whether the target path is locked"
	}
}

// ScheduleRunAtRequired reports a one-time job without an execution time.
func (l Locale) ScheduleRunAtRequired() string {
	switch l {
	case ZhCn:
		return "请选择执行时间"
	case RuRu:
		return "Выберите время выполнения"
	case JaJp:
		return "実行時刻を選択してください"
	default:
		return "Choose an execution time"
	}
}

// ScheduleTimeInvalid reports an unparsable execution time.
func (l Locale) ScheduleTimeInvalid() string {
	switch l {
	case ZhCn:
		return "执行时间格式无效"
	case RuRu:
		return "Недействительный формат времени выполнения"
	case JaJp:
		return "実行時刻の形式が無効です"
	default:
		return "The execution time format is invalid"
	}
}

// ScheduleTimeInPast reports a one-time job scheduled in the past.
func (l Locale) ScheduleTimeInPast() string {
	switch l {
	case ZhCn:
		return "执行时间必须晚于当前时间"
	case RuRu:
		return "Время выполнения должно быть позже текущего момента"
	case JaJp:
		return "実行時刻は現在時刻より後である必要があります"
	default:
		return "The execution time must be in the future"
	}
}

// ScheduleIntervalRequired reports an interval job without an interval.
func (l Locale) ScheduleIntervalRequired() string {
	switch l {
	case ZhCn:
		return "请填写执行间隔"
	case RuRu:
		return "Укажите интервал выполнения"
	case JaJp:
		return "実行間隔を入力してください"
	default:
		return "Enter an execution interval"
	}
}

// ScheduleIntervalOutOfRange reports an out-of-range interval.
func (l Locale) ScheduleIntervalOutOfRange() string {
	switch l {
	case ZhCn:
		return "执行间隔超出允许范围"
	case RuRu:
		return "Интервал выполнения выходит за допустимый диапазон"
	case JaJp:
		return "実行間隔が許容範囲を超えています"
	default:
		return "The execution interval is out of the allowed range"
	}
}

// ScheduleWeekdayInvalid reports a weekday outside 0-6.
func (l Locale) ScheduleWeekdayInvalid() string {
	switch l {
	case ZhCn:
		return "星期取值无效"
	case RuRu:
		return "Недействительное значение дня недели"
	case JaJp:
		return "曜日の値が無効です"
	default:
		return "The weekday value is invalid"
	}
}

// ScheduleJobNotFound reports an unknown scheduled job id.
func (l Locale) ScheduleJobNotFound() string {
	switch l {
	case ZhCn:
		return "定时任务不存在"
	case RuRu:
		return "Запланированная задача не существует"
	case JaJp:
		return "スケジュールタスクが存在しません"
	default:
		return "The scheduled job does not exist"
	}
}

// ScheduleNoNextRun reports enabling a job that has no future run time.
func (l Locale) ScheduleNoNextRun() string {
	switch l {
	case ZhCn:
		return "该任务已没有可执行的下次时间"
	case RuRu:
		return "У этой задачи больше нет времени следующего запуска"
	case JaJp:
		return "このタスクには次の実行時刻がありません"
	default:
		return "This job has no future run time"
	}
}

// === OS notifications ===

// NotifyResourceAlertTitle is the title of the resource threshold alert.
func (l Locale) NotifyResourceAlertTitle() string {
	return l.trayText(
		"资源使用告警", "Resource Alert", "Предупреждение о ресурсах", "リソース使用の警告")
}

// NotifyResourceMetric localizes the metric name used in alert notifications.
func (l Locale) NotifyResourceMetric(metric string) string {
	switch metric {
	case "cpu":
		return "CPU"
	case "memory":
		return l.trayText("内存", "Memory", "Память", "メモリ")
	case "disk":
		return l.trayText("磁盘", "Disk", "Диск", "ディスク")
	default:
		return l.trayText("资源", "Resource", "Ресурс", "リソース")
	}
}

// NotifyResourceAlertBody formats the resource threshold alert body.
func (l Locale) NotifyResourceAlertBody(instance, metric, value, threshold string) string {
	switch l {
	case ZhCn:
		return fmt.Sprintf("%s：%s 当前 %s，阈值 %s", instance, metric, value, threshold)
	case RuRu:
		return fmt.Sprintf("%s: %s — %s (порог: %s)", instance, metric, value, threshold)
	case JaJp:
		return fmt.Sprintf("%s：%s が %s（しきい値 %s）", instance, metric, value, threshold)
	default:
		return fmt.Sprintf("%s: %s at %s (threshold %s)", instance, metric, value, threshold)
	}
}

// NotifyInstanceExitTitle is the title of the unexpected instance exit alert.
func (l Locale) NotifyInstanceExitTitle() string {
	return l.trayText(
		"实例已意外退出", "Instance Exited Unexpectedly", "Экземпляр неожиданно завершился", "インスタンスが予期せず終了しました")
}

// NotifyInstanceExitBody formats the unexpected exit alert body.
func (l Locale) NotifyInstanceExitBody(instance, detail string) string {
	switch l {
	case ZhCn, JaJp:
		return instance + "：" + detail
	default:
		return instance + ": " + detail
	}
}

// NotifyInstanceExitRestarting describes an in-progress auto-restart.
func (l Locale) NotifyInstanceExitRestarting(attempt, maxRetries uint32) string {
	switch l {
	case ZhCn:
		return fmt.Sprintf("自动重启中（第 %d/%d 次）", attempt, maxRetries)
	case RuRu:
		return fmt.Sprintf("автоматический перезапуск (попытка %d из %d)", attempt, maxRetries)
	case JaJp:
		return fmt.Sprintf("自動再起動中（%d/%d 回目）", attempt, maxRetries)
	default:
		return fmt.Sprintf("auto-restarting (attempt %d of %d)", attempt, maxRetries)
	}
}

// NotifyInstanceExitRetriesExhausted describes an exhausted auto-restart budget.
func (l Locale) NotifyInstanceExitRetriesExhausted() string {
	return l.trayText(
		"自动重启次数已用完", "auto-restart retries exhausted", "попытки автоматического перезапуска исчерпаны", "自動再起動の上限に達しました")
}

// NotifyTaskFinishedTitle is the title of a finished task notification.
func (l Locale) NotifyTaskFinishedTitle(kind string, succeeded bool) string {
	switch kind {
	case "download":
		if succeeded {
			return l.trayText("下载完成", "Download Completed", "Загрузка завершена", "ダウンロード完了")
		}
		return l.trayText("下载失败", "Download Failed", "Ошибка загрузки", "ダウンロード失敗")
	case "deploy":
		if succeeded {
			return l.trayText("部署完成", "Deployment Completed", "Развёртывание завершено", "デプロイ完了")
		}
		return l.trayText("部署失败", "Deployment Failed", "Ошибка развёртывания", "デプロイ失敗")
	case "backup":
		if succeeded {
			return l.trayText("备份完成", "Backup Completed", "Резервное копирование завершено", "バックアップ完了")
		}
		return l.trayText("备份失败", "Backup Failed", "Ошибка резервного копирования", "バックアップ失敗")
	case "repair":
		if succeeded {
			return l.trayText("修复完成", "Repair Completed", "Восстановление завершено", "修復完了")
		}
		return l.trayText("修复失败", "Repair Failed", "Ошибка восстановления", "修復失敗")
	default:
		if succeeded {
			return l.trayText("任务完成", "Task Completed", "Задача выполнена", "タスク完了")
		}
		return l.trayText("任务失败", "Task Failed", "Задача не выполнена", "タスク失敗")
	}
}

// NotifyScheduledJobTitle is the title of a scheduled job outcome notification.
func (l Locale) NotifyScheduledJobTitle(succeeded bool) string {
	if succeeded {
		return l.trayText(
			"定时任务完成", "Scheduled Task Completed", "Запланированная задача выполнена", "スケジュールタスク完了")
	}
	return l.trayText(
		"定时任务失败", "Scheduled Task Failed", "Запланированная задача не выполнена", "スケジュールタスク失敗")
}

// NotifyScheduledAction localizes a scheduled job action label.
func (l Locale) NotifyScheduledAction(action string) string {
	switch action {
	case "start_instance":
		return l.trayText("启动实例", "Start instance", "Запуск экземпляра", "インスタンスを起動")
	case "stop_instance":
		return l.trayText("停止实例", "Stop instance", "Остановка экземпляра", "インスタンスを停止")
	case "backup":
		return l.trayText("备份", "Backup", "Резервное копирование", "バックアップ")
	case "hot_backup":
		return l.trayText("备份并重启", "Back up and restart", "Резервное копирование с перезапуском", "バックアップして再起動")
	case "clear_cache":
		return l.trayText("清理缓存", "Clear cache", "Очистка кэша", "キャッシュをクリア")
	default:
		return action
	}
}

// NotifyScheduledJobBody formats a scheduled job outcome notification body.
func (l Locale) NotifyScheduledJobBody(name, action string) string {
	switch l {
	case ZhCn, JaJp:
		return name + "（" + action + "）"
	default:
		return name + " (" + action + ")"
	}
}

// NotifyUpdateAvailableTitle is the title of the launcher update notification.
func (l Locale) NotifyUpdateAvailableTitle() string {
	return l.trayText(
		"发现新版本", "Update Available", "Доступно обновление", "新しいバージョンが利用可能です")
}

// NotifyUpdateAvailableBody formats the launcher update notification body.
func (l Locale) NotifyUpdateAvailableBody(version string) string {
	switch l {
	case ZhCn:
		return "AstrBot Go " + version + " 已可用"
	case RuRu:
		return "Доступна версия AstrBot Go " + version
	case JaJp:
		return "AstrBot Go " + version + " が利用可能です"
	default:
		return "AstrBot Go " + version + " is available"
	}
}

// TrayShow is the tray menu label for showing the main window.
func (l Locale) TrayShow() string {
	return l.trayText(
		"显示窗口", "Show Window", "Показать окно", "ウィンドウを表示")
}

// TrayQuit is the tray menu label for quitting the application.
func (l Locale) TrayQuit() string {
	return l.trayText(
		"退出", "Quit", "Выход", "終了")
}

// TraySettings is the tray menu label for opening settings.
func (l Locale) TraySettings() string {
	return l.trayText(
		"打开设置", "Open Settings", "Открыть настройки", "設定を開く")
}

// TrayChat is the tray menu label for opening chat.
func (l Locale) TrayChat() string {
	return l.trayText(
		"打开聊天", "Open Chat", "Открыть чат", "チャットを開く")
}

// TrayOpenWebUI is the tray menu label for opening an instance WebUI.
func (l Locale) TrayOpenWebUI() string {
	return l.trayText(
		"打开 WebUI", "Open WebUI", "Открыть WebUI", "WebUI を開く")
}

// TrayStart is the tray menu label for starting an instance.
func (l Locale) TrayStart() string {
	return l.trayText(
		"启动", "Start", "Запустить", "起動")
}

// TrayRestart is the tray menu label for restarting an instance.
func (l Locale) TrayRestart() string {
	return l.trayText(
		"重启", "Restart", "Перезапустить", "再起動")
}

// TrayNoInstances is the tray menu label when no instances exist.
func (l Locale) TrayNoInstances() string {
	return l.trayText(
		"暂无实例", "No instances", "Нет экземпляров", "インスタンスなし")
}

// TrayInstances is the tray submenu label for the instance count.
func (l Locale) TrayInstances(total int) string {
	switch l {
	case ZhCn:
		return fmt.Sprintf("实例（%d）", total)
	case RuRu:
		return fmt.Sprintf("Экземпляры (%d)", total)
	case JaJp:
		return fmt.Sprintf("インスタンス（%d）", total)
	default:
		return fmt.Sprintf("Instances (%d)", total)
	}
}

// TrayStatus is the tray tooltip status for running and total instances.
func (l Locale) TrayStatus(running, total int) string {
	switch l {
	case ZhCn:
		return fmt.Sprintf("%d 个运行中 · 共 %d 个实例", running, total)
	case RuRu:
		return fmt.Sprintf("Работает: %d · всего: %d", running, total)
	case JaJp:
		return fmt.Sprintf("%d 個実行中 · 全 %d 個", running, total)
	default:
		return fmt.Sprintf("%d running · %d total", running, total)
	}
}

// InstanceState labels an instance state in the tray menu.
func (l Locale) InstanceState(state string) string {
	switch state {
	case "running":
		return l.trayText("运行中", "Running", "Работает", "実行中")
	case "starting":
		return l.trayText("启动中", "Starting", "Запуск", "起動中")
	case "stopping":
		return l.trayText("停止中", "Stopping", "Остановка", "停止中")
	default:
		return l.trayText("已停止", "Stopped", "Остановлен", "停止済み")
	}
}

// TrayDurationLessMinute labels a run duration under one minute.
func (l Locale) TrayDurationLessMinute() string {
	return l.trayText(
		"< 1 分", "< 1 min", "< 1 мин", "1 分未満")
}

// TrayDurationMinutes labels a run duration in minutes.
func (l Locale) TrayDurationMinutes(minutes int) string {
	switch l {
	case ZhCn:
		return fmt.Sprintf("%d 分", minutes)
	case RuRu:
		return fmt.Sprintf("%d мин", minutes)
	case JaJp:
		return fmt.Sprintf("%d 分", minutes)
	default:
		return fmt.Sprintf("%d min", minutes)
	}
}

// TrayDurationHours labels a run duration in whole hours.
func (l Locale) TrayDurationHours(hours int) string {
	switch l {
	case ZhCn:
		return fmt.Sprintf("%d 小时", hours)
	case RuRu:
		return fmt.Sprintf("%d ч", hours)
	case JaJp:
		return fmt.Sprintf("%d 時間", hours)
	default:
		return fmt.Sprintf("%d h", hours)
	}
}

// TrayDurationHoursMinutes labels a run duration with hours and minutes.
func (l Locale) TrayDurationHoursMinutes(hours, minutes int) string {
	switch l {
	case ZhCn:
		return fmt.Sprintf("%d 小时 %d 分", hours, minutes)
	case RuRu:
		return fmt.Sprintf("%d ч %d мин", hours, minutes)
	case JaJp:
		return fmt.Sprintf("%d 時間 %d 分", hours, minutes)
	default:
		return fmt.Sprintf("%d h %d min", hours, minutes)
	}
}

func (l Locale) trayText(zh, en, ru, ja string) string {
	switch l {
	case ZhCn:
		return zh
	case RuRu:
		return ru
	case JaJp:
		return ja
	default:
		return en
	}
}

// localeFromTag maps an OS locale tag onto a supported locale.
func localeFromTag(tag string) Locale {
	normalized := strings.ToLower(strings.TrimSpace(tag))
	switch {
	case strings.HasPrefix(normalized, "zh"):
		return ZhCn
	case strings.HasPrefix(normalized, "ru"):
		return RuRu
	case strings.HasPrefix(normalized, "ja"):
		return JaJp
	case strings.HasPrefix(normalized, "en"):
		return EnUs
	default:
		return defaultLocale
	}
}
