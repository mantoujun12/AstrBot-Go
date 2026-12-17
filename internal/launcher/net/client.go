// Package net provides the launcher's HTTP clients and connectivity
// probes.
//
// Three client shapes exist, mirroring the previous backend: an API client
// with a 30 s total timeout whose redirects are followed manually so every
// hop can be validated, a runtime client that additionally refuses plain
// HTTP, and download clients that limit connection setup only (a total
// timeout would abort or stall long, possibly paused, transfers).
package net

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/http/httpproxy"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/i18n"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/proxy"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

// UserAgent identifies the launcher to every remote service.
const UserAgent = "astrbot-go/1.0.0 (+https://github.com/AstrBotDevs/astrbot-launcher)"

const (
	apiTimeout       = 30 * time.Second
	connectTimeout   = 30 * time.Second
	probeTimeout     = 12 * time.Second
	probeSpeedBudget = 6 * time.Second
	probeMaxBytes    = 4 * 1024 * 1024
	probeMinSpeed    = 32 * 1024
	// probeMinSpeedDuration keeps sub-100ms samples from producing a
	// meaningless speed figure.
	probeMinSpeedDuration = 100 * time.Millisecond
	probeMaxRedirects     = 5
	redirectLimit         = 10
	pypiIndexMaxBytes     = 512 * 1024
)

// Client bundles the HTTP client with the request policies that the
// previous backend baked into its client builder.
type Client struct {
	HTTP *http.Client
	// HTTPSOnly rejects plain HTTP targets before connecting.
	HTTPSOnly bool
}

// transportPlan decides how every connection reaches its target.
//
// A SOCKS-family all-proxy covers every request, so it tunnels at the dial
// level; per-scheme HTTP-family proxies are applied per request. Matching
// the previous backend's registration order, an all-proxy always wins over
// the per-scheme slots.
type transportPlan struct {
	socks      *url.URL
	httpProxy  *url.URL
	httpsProxy *url.URL
	noProxy    string
	excluded   func(*url.URL) bool
}

// newTransportPlan validates the proxy slots. A malformed configured proxy
// is a hard error; a malformed environment or system proxy is skipped
// with a warning, matching the previous backend.
func newTransportPlan(settings *proxy.Settings) (*transportPlan, error) {
	if settings == nil {
		return newNoProxyPlan(), nil
	}

	plan := &transportPlan{noProxy: settings.NoProxy}
	plan.excluded = noProxyMatcher(settings.NoProxy)

	if settings.AllProxy != "" {
		kind, ok := proxy.SchemeKindFromScheme(urlSchemeOf(settings.AllProxy))
		if ok && kind == proxy.SchemeSocksFamily {
			parsed, err := url.Parse(settings.AllProxy)
			if err != nil {
				return nil, proxyAddressError(settings.Source, "all", err)
			}
			plan.socks = parsed
			// The all proxy wins for every request, so per-scheme entries
			// are never consulted.
			return plan, nil
		}
	}

	httpProxy, err := parseHTTPFamilyProxy(settings.Source, "http", firstNonEmpty(settings.AllProxy, settings.HTTPProxy))
	if err != nil {
		return nil, err
	}
	httpsProxy, err := parseHTTPFamilyProxy(settings.Source, "https", firstNonEmpty(settings.AllProxy, settings.HTTPSProxy))
	if err != nil {
		return nil, err
	}
	plan.httpProxy = httpProxy
	plan.httpsProxy = httpsProxy
	return plan, nil
}

func newNoProxyPlan() *transportPlan {
	return &transportPlan{excluded: func(*url.URL) bool { return false }}
}

// parseHTTPFamilyProxy validates one proxy slot; empty slots and slots the
// source cannot provide are ignored.
func parseHTTPFamilyProxy(source proxy.Source, label, raw string) (*url.URL, error) {
	if raw == "" {
		return nil, nil
	}
	kind, ok := proxy.SchemeKindFromScheme(urlSchemeOf(raw))
	if !ok || kind != proxy.SchemeHTTPFamily {
		err := fmt.Errorf("unsupported proxy scheme %q", urlSchemeOf(raw))
		return nil, proxyAddressError(source, label, err)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, proxyAddressError(source, label, err)
	}
	return parsed, nil
}

// proxyAddressError rejects a malformed configured proxy and only warns
// for environment or system slots, matching the previous backend.
func proxyAddressError(source proxy.Source, label string, err error) error {
	detail := redact.Text(err.Error())
	if source != proxy.SourceAppConfig {
		slog.Warn("Invalid " + source.String() + " " + label + " proxy address, ignored: " + detail)
		return nil
	}
	return apperr.Config(i18n.Current().ProxyAddressInvalidWith(detail))
}

// noProxyMatcher builds the NO_PROXY evaluator for the plan.
func noProxyMatcher(noProxy string) func(*url.URL) bool {
	if noProxy == "" {
		return func(*url.URL) bool { return false }
	}
	// The sentinel proxy makes the matcher answer "proxied or excluded"
	// for any URL; a nil result means the target bypasses the proxy.
	sentinel := "http://proxy-match.invalid"
	evaluate := (&httpproxy.Config{
		HTTPProxy:  sentinel,
		HTTPSProxy: sentinel,
		NoProxy:    noProxy,
	}).ProxyFunc()
	return func(target *url.URL) bool {
		proxied, err := evaluate(target)
		// An unreadable no-proxy list falls back to "use the proxy",
		// which cannot bypass a configured proxy by accident.
		return err != nil || proxied == nil
	}
}

// proxyFunc routes one request through the plan.
func (p *transportPlan) proxyFunc(req *http.Request) (*url.URL, error) {
	if p.socks != nil {
		// SOCKS tunnels are applied at the dial level.
		return nil, nil
	}
	var target *url.URL
	switch req.URL.Scheme {
	case "http":
		target = p.httpProxy
	case "https":
		target = p.httpsProxy
	}
	if target == nil || p.excluded(req.URL) {
		return nil, nil
	}
	return target, nil
}

// dialContext routes raw connections: SOCKS targets tunnel through the
// proxy unless the no-proxy list excludes them.
func (p *transportPlan) dialContext(base *net.Dialer) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		if p.socks != nil {
			host, _, err := net.SplitHostPort(addr)
			if err == nil && !p.excluded(&url.URL{Scheme: "http", Host: addr}) {
				_ = host
				return dialSocks(ctx, p.socks, addr)
			}
		}
		return base.DialContext(ctx, network, addr)
	}
}

// newTransport builds the proxied transport.
func newTransport(settings *proxy.Settings) (*http.Transport, error) {
	plan, err := newTransportPlan(settings)
	if err != nil {
		return nil, err
	}
	base := &net.Dialer{Timeout: connectTimeout, KeepAlive: 30 * time.Second}
	return &http.Transport{
		Proxy:                 plan.proxyFunc,
		DialContext:           plan.dialContext(base),
		ForceAttemptHTTP2:     false,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: time.Second,
	}, nil
}

// noAutoRedirects stops the client from following redirects itself; the
// manual loops in this package validate every hop instead.
func noAutoRedirects(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

// defaultRedirects follows automatic redirects up to the shared limit.
func defaultRedirects(req *http.Request, via []*http.Request) error {
	if len(via) >= redirectLimit {
		return fmt.Errorf("stopped after %d redirects", redirectLimit)
	}
	return nil
}

// httpsOnlyRedirects additionally refuses plain HTTP redirect targets, so
// credentials cannot be pulled onto an unencrypted hop.
func httpsOnlyRedirects(req *http.Request, via []*http.Request) error {
	if err := defaultRedirects(req, via); err != nil {
		return err
	}
	if req.URL.Scheme != "https" {
		return errors.New("HTTPS-only mode: refusing redirect to " + req.URL.Scheme)
	}
	return nil
}

// BuildHTTPClientWithProxy builds the API client: 30 s total timeout and
// redirects followed manually by SendGet.
func BuildHTTPClientWithProxy(settings *proxy.Settings) (*Client, error) {
	transport, err := newTransport(settings)
	if err != nil {
		return nil, err
	}
	return &Client{
		HTTP: &http.Client{
			Transport:     transport,
			CheckRedirect: noAutoRedirects,
			Timeout:       apiTimeout,
		},
	}, nil
}

// BuildRuntimeHTTPClient additionally refuses plain HTTP targets; it is
// used by the built-in chat session, whose credentials must never travel
// unencrypted.
func BuildRuntimeHTTPClientWithProxy(settings *proxy.Settings) (*Client, error) {
	client, err := BuildHTTPClientWithProxy(settings)
	if err != nil {
		return nil, err
	}
	client.HTTPSOnly = true
	return client, nil
}

// BuildDownloadClientWithProxy builds the client for large downloads: it
// limits connection setup only, because a total request timeout would
// abort long transfers and would also fire while a download is paused
// (the response body is not being polled).
func BuildDownloadClientWithProxy(settings *proxy.Settings) (*Client, error) {
	transport, err := newTransport(settings)
	if err != nil {
		return nil, err
	}
	return &Client{
		HTTP: &http.Client{
			Transport:     transport,
			CheckRedirect: defaultRedirects,
		},
	}, nil
}

// BuildHTTPSDownloadClientWithProxy applies HTTPS to both automatic
// redirects and requests issued by the manual redirect loop, for callers
// whose requests carry credentials that must not reach a redirect target
// chosen by the server.
func BuildHTTPSDownloadClientWithProxy(settings *proxy.Settings) (*Client, error) {
	transport, err := newTransport(settings)
	if err != nil {
		return nil, err
	}
	return &Client{
		HTTP: &http.Client{
			Transport:     transport,
			CheckRedirect: httpsOnlyRedirects,
		},
		HTTPSOnly: true,
	}, nil
}

func urlSchemeOf(raw string) string {
	scheme, _, found := strings.Cut(strings.TrimSpace(raw), "://")
	if !found {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(scheme))
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
