// Package proxy resolves the launcher's proxy settings.
//
// A proxy is a single URL in the app config, but the process environment
// and the Windows system proxy can also provide one. Resolution picks the
// app-configured proxy first, then the environment, then the system
// proxy. HTTP-family proxies are applied per-scheme (http/https) and a
// SOCKS-family proxy covers every request.
package proxy

import (
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/i18n"
)

// DefaultNoProxyValue keeps loopback, private, and link-local traffic
// direct whenever the app config provides the proxy.
const DefaultNoProxyValue = "localhost,.localhost,localhost.localdomain,.local,.internal,.home.arpa," +
	"127.0.0.0/8,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,169.254.0.0/16,100.64.0.0/10," +
	"::1/128,fc00::/7,fe80::/10"

// envSlots lists the proxy environment variables and their lowercase
// aliases, in resolution order.
var envSlots = [][2]string{
	{"ALL_PROXY", "all_proxy"},
	{"HTTP_PROXY", "http_proxy"},
	{"HTTPS_PROXY", "https_proxy"},
	{"NO_PROXY", "no_proxy"},
}

// lookupEnv is the seam for environment access; tests override it.
var lookupEnv = os.LookupEnv

// SchemeKind separates HTTP-family from SOCKS-family proxy URLs.
type SchemeKind int

const (
	SchemeHTTPFamily SchemeKind = iota
	SchemeSocksFamily
)

// SchemeKindFromScheme classifies a proxy URL scheme.
func SchemeKindFromScheme(scheme string) (SchemeKind, bool) {
	switch strings.ToLower(strings.TrimSpace(scheme)) {
	case "http", "https":
		return SchemeHTTPFamily, true
	case "socks", "socks4", "socks4a", "socks5", "socks5h":
		return SchemeSocksFamily, true
	default:
		return SchemeHTTPFamily, false
	}
}

// schemeKind classifies a full proxy URL; ok is false when the URL has no
// supported scheme.
func schemeKind(rawURL string) (SchemeKind, bool) {
	scheme, _, found := strings.Cut(strings.TrimSpace(rawURL), "://")
	if !found {
		return SchemeHTTPFamily, false
	}
	return SchemeKindFromScheme(scheme)
}

// Source records which layer provided the proxy settings.
type Source int

const (
	SourceAppConfig Source = iota
	SourceEnvironment
	SourceSystem
)

// String names the source for diagnostics.
func (s Source) String() string {
	switch s {
	case SourceAppConfig:
		return "configured"
	case SourceEnvironment:
		return "environment"
	case SourceSystem:
		return "system"
	default:
		return "unknown"
	}
}

// Settings are resolved proxy slots. An empty string means the slot is
// unset; values are normalized at construction.
type Settings struct {
	Source     Source
	AllProxy   string
	HTTPProxy  string
	HTTPSProxy string
	NoProxy    string
}

// NewSettings normalizes the slot values into settings.
func NewSettings(source Source, allProxy, httpProxy, httpsProxy, noProxy string) Settings {
	return Settings{
		Source:     source,
		AllProxy:   normalizeOptional(allProxy),
		HTTPProxy:  normalizeOptional(httpProxy),
		HTTPSProxy: normalizeOptional(httpsProxy),
		NoProxy:    normalizeOptional(noProxy),
	}
}

// HasProxy reports whether any proxy slot is set.
func (s Settings) HasProxy() bool {
	return s.AllProxy != "" || s.HTTPProxy != "" || s.HTTPSProxy != ""
}

// WithNoProxy replaces the no-proxy list with a normalized value.
func (s Settings) WithNoProxy(noProxy string) Settings {
	s.NoProxy = normalizeOptional(noProxy)
	return s
}

// Fields are the raw proxy form fields from the settings page.
type Fields struct {
	URL      string
	Port     string
	Username string
	Password string
}

// NewFields trims the form values; an empty URL clears every field so the
// app proxy can be removed with one empty submission.
func NewFields(rawURL, port, username, password string) Fields {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return Fields{}
	}
	return Fields{
		URL:      rawURL,
		Port:     strings.TrimSpace(port),
		Username: strings.TrimSpace(username),
		Password: strings.TrimSpace(password),
	}
}

// BuildProxyURL combines the form fields into a single proxy URL. An empty
// URL produces an empty result, meaning "no proxy".
func BuildProxyURL(rawURL, port, username, password string) (string, error) {
	trimmedURL := strings.TrimSpace(rawURL)
	if trimmedURL == "" {
		return "", nil
	}

	parsed, err := url.Parse(trimmedURL)
	if err != nil {
		return "", apperr.Config(i18n.Current().ProxyAddressInvalidWith(err.Error()))
	}

	trimmedPort := strings.TrimSpace(port)
	if trimmedPort != "" {
		parsedPort, err := strconv.ParseUint(trimmedPort, 10, 16)
		if err != nil {
			return "", apperr.Config(i18n.Current().ProxyAddressInvalidWith(err.Error()))
		}
		if parsed.Hostname() == "" {
			return "", apperr.Config(i18n.Current().ProxyAddressInvalid())
		}
		parsed.Host = joinHostPort(parsed.Hostname(), strconv.FormatUint(parsedPort, 10))
	}

	trimmedUsername := strings.TrimSpace(username)
	trimmedPassword := strings.TrimSpace(password)
	if trimmedUsername != "" || trimmedPassword != "" {
		if trimmedPassword == "" {
			parsed.User = url.User(trimmedUsername)
		} else {
			parsed.User = url.UserPassword(trimmedUsername, trimmedPassword)
		}
	}

	return parsed.String(), nil
}

// NormalizeProxyURLWithScheme ensures a raw proxy address carries a scheme,
// returning the normalized URL and its lowercase scheme.
func NormalizeProxyURLWithScheme(raw, defaultScheme string) (string, string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", "", false
	}
	if scheme, _, found := strings.Cut(trimmed, "://"); found {
		return trimmed, strings.ToLower(strings.TrimSpace(scheme)), true
	}
	return strings.ToLower(defaultScheme) + "://" + trimmed, strings.ToLower(defaultScheme), true
}

// BuildSingleURLProxySettings routes one proxy URL into the right slots:
// a SOCKS-family URL covers every request, an HTTP-family URL covers both
// schemes. An empty URL produces nil, meaning "no proxy".
func BuildSingleURLProxySettings(source Source, fields Fields, noProxy string) (*Settings, error) {
	proxyURL, err := BuildProxyURL(fields.URL, fields.Port, fields.Username, fields.Password)
	if err != nil {
		return nil, err
	}
	if proxyURL == "" {
		return nil, nil
	}

	kind, ok := schemeKind(proxyURL)
	if !ok {
		return nil, apperr.Config(i18n.Current().ProxySchemeUnsupported())
	}

	var settings Settings
	if kind == SchemeSocksFamily {
		settings = NewSettings(source, proxyURL, "", "", "")
	} else {
		settings = NewSettings(source, "", proxyURL, proxyURL, "")
	}
	result := settings.WithNoProxy(noProxy)
	return &result, nil
}

// ParseConfiguredProxySettings reads the app-configured proxy from the
// config record, resolving the stored password from the credential store.
func ParseConfiguredProxySettings(cfg *config.AppConfig) (*Settings, error) {
	fields := NewFields(cfg.ProxyURL, cfg.ProxyPort, cfg.ProxyUsername, cfg.EffectiveProxyPassword())
	return BuildSingleURLProxySettings(SourceAppConfig, fields, DefaultNoProxyValue)
}

// EnvironmentProxySettings reads proxy slots from the environment.
// A SOCKS-family proxy always covers every request, so it is moved into
// the all slot; an HTTP-family all slot is split into the per-scheme slots.
func EnvironmentProxySettings() *Settings {
	allProxy := firstEnvValue(envSlots[0])
	httpProxy := firstEnvValue(envSlots[1])
	httpsProxy := firstEnvValue(envSlots[2])
	noProxy := firstEnvValue(envSlots[3])

	if allProxy != "" {
		if kind, ok := schemeKind(allProxy); ok && kind == SchemeHTTPFamily {
			if httpProxy == "" {
				httpProxy = allProxy
			}
			if httpsProxy == "" {
				httpsProxy = allProxy
			}
			allProxy = ""
		}
	}

	if httpProxy != "" {
		if kind, ok := schemeKind(httpProxy); ok && kind == SchemeSocksFamily {
			if allProxy == "" {
				allProxy = httpProxy
			}
			httpProxy = ""
		}
	}

	if httpsProxy != "" {
		if kind, ok := schemeKind(httpsProxy); ok && kind == SchemeSocksFamily {
			if allProxy == "" {
				allProxy = httpsProxy
			}
			httpsProxy = ""
		}
	}

	settings := NewSettings(SourceEnvironment, allProxy, httpProxy, httpsProxy, noProxy)
	if !settings.HasProxy() {
		return nil
	}
	return &settings
}

// ResolveProxyWithFallbacks picks the first usable proxy layer:
// the configured proxy, then the environment, then the system proxy.
func ResolveProxyWithFallbacks(configured *Settings) *Settings {
	if configured != nil && configured.HasProxy() {
		return configured
	}
	if environment := EnvironmentProxySettings(); environment != nil {
		return environment
	}
	return sysproxyRead()
}

// ResolveProxyFromConfig resolves the proxy for the app, with fallbacks.
func ResolveProxyFromConfig(cfg *config.AppConfig) (*Settings, error) {
	configured, err := ParseConfiguredProxySettings(cfg)
	if err != nil {
		return nil, err
	}
	return ResolveProxyWithFallbacks(configured), nil
}

func normalizeOptional(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}
	return trimmed
}

func firstEnvValue(slot [2]string) string {
	for _, key := range slot {
		if value, ok := lookupEnv(key); ok {
			if normalized := normalizeOptional(value); normalized != "" {
				return normalized
			}
		}
	}
	return ""
}

// joinHostPort joins a host and port without the net package's IPv6
// bracketing surprises for already-bracketed hosts.
func joinHostPort(host, port string) string {
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		return host + ":" + port
	}
	if strings.Contains(host, ":") {
		return "[" + host + "]:" + port
	}
	return host + ":" + port
}
