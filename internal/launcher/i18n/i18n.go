// Package i18n localizes backend diagnostics that travel inside the
// frontend error envelope. Only the messages used by the ported backend
// modules live here; user-facing UI copy stays in the frontend locale
// files. Message strings match the previous Rust backend verbatim so
// translated error text is unchanged.
package i18n

import (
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
