package net

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/proxy"
)

func TestHTTPSDownloadClientRejectsPlainHTTPBeforeConnecting(t *testing.T) {
	client, err := BuildHTTPSDownloadClientWithProxy(nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = SendGetOpt(context.Background(), client, "http://127.0.0.1:0/", false, probeTimeout)
	if !errors.Is(err, ErrHTTPSOnly) {
		t.Errorf("plain HTTP through an HTTPS-only client returned %v", err)
	}
}

func TestExtractWheelURLPrefersPurePythonWheel(t *testing.T) {
	html := `<a href="../../packages/foo-1.0-cp312-cp312-win_amd64.whl#sha256=abc">a</a>
            <a href='../../packages/foo-1.0-py3-none-any.whl#sha256=def'>b</a>`
	href, found := extractWheelURL(html)
	if !found || href != "../../packages/foo-1.0-py3-none-any.whl#sha256=def" {
		t.Errorf("extractWheelURL = %q (found=%v)", href, found)
	}
}

func TestExtractWheelURLPicksFirstWheelAsFallback(t *testing.T) {
	href, found := extractWheelURL(`<a href='/packages/a-1.0-cp312.whl'>a</a>`)
	if !found || href != "/packages/a-1.0-cp312.whl" {
		t.Errorf("extractWheelURL = %q (found=%v)", href, found)
	}
	if _, found := extractWheelURL("<a href='/simple/pip/'>none</a>"); found {
		t.Error("a page without wheels must not yield a URL")
	}
}

type blockingProbeBody struct {
	data   []byte
	closed chan struct{}
	once   sync.Once
}

func (b *blockingProbeBody) Read(p []byte) (int, error) {
	if len(b.data) > 0 {
		n := copy(p, b.data)
		b.data = b.data[n:]
		return n, nil
	}
	<-b.closed
	return 0, errors.New("body closed at speed budget")
}

func (b *blockingProbeBody) Close() error {
	b.once.Do(func() { close(b.closed) })
	return nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func TestProbeEndpointEnforcesSpeedBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("speed budget test waits for the six second budget")
	}
	previousLookup := resolveLookup
	resolveLookup = func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("8.8.8.8")}}, nil
	}
	defer func() { resolveLookup = previousLookup }()

	payload := bytes.Repeat([]byte("a"), 64*1024)
	client := &Client{HTTP: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode:    http.StatusOK,
			Body:          &blockingProbeBody{data: append([]byte(nil), payload...), closed: make(chan struct{})},
			Header:        make(http.Header),
			ContentLength: -1,
			Request:       request,
		}, nil
	})}}
	started := time.Now()
	result, err := ProbeEndpoint(context.Background(), client, "https://speed.example.com/file", ProbeStageSpeed, false)
	elapsed := time.Since(started)
	if err != nil {
		t.Fatal(err)
	}
	if elapsed >= probeTimeout {
		t.Fatalf("speed probe used the full %v instead of the %v budget", elapsed, probeSpeedBudget)
	}
	if result.Bytes < uint64(len(payload)) || result.SpeedBps == nil {
		t.Errorf("result = %+v", result)
	}
}

func TestComputeSpeedRejectsSmallOrFastSamples(t *testing.T) {
	if _, valid := computeSpeedBps(1024, time.Second); valid {
		t.Error("small samples must not produce a speed")
	}
	if _, valid := computeSpeedBps(64*1024, 50*time.Millisecond); valid {
		t.Error("short samples must not produce a speed")
	}
	speed, valid := computeSpeedBps(64*1024, 500*time.Millisecond)
	if !valid || speed-131072.0 > 1.0 {
		t.Errorf("speed = %f (valid=%v)", speed, valid)
	}
}

func TestProbeURLRequiresHTTPSchemeAndHost(t *testing.T) {
	for _, target := range []string{
		"https://pypi.org/simple/",
		"http://mirror.example.com:8080/simple",
	} {
		if _, err := parseProbeURL(target); err != nil {
			t.Errorf("parseProbeURL(%s) failed: %v", target, err)
		}
	}
	for _, target := range []string{
		"ftp://pypi.org/simple/",
		"file:///etc/passwd",
		"http://",
		"not a url",
		"http://localhost:8080/",
	} {
		if _, err := parseProbeURL(target); err == nil {
			t.Errorf("parseProbeURL(%s) must be rejected", target)
		}
	}
}

func TestProbeHostPolicyDeniesLocalDestinations(t *testing.T) {
	denied := []string{
		"localhost",
		"LOCALHOST.",
		"api.localhost",
		"printer.local",
		"metadata.internal",
		"127.0.0.1",
		"10.1.2.3",
		"172.16.0.1",
		"192.168.1.1",
		"169.254.169.254",
		"224.0.0.1",
		"0.0.0.0",
		"0.0.0.1",
		"255.255.255.255",
		"[::1]",
		"::",
		"fc00::1",
		"fd12:3456::1",
		"fe80::1",
		"ff02::1",
		"100.64.0.1",
		"192.0.2.1",
		"198.18.0.1",
		"240.0.0.1",
		"::ffff:127.0.0.1",
		"::ffff:192.168.0.1",
	}
	for _, host := range denied {
		if !probeHostIsDenied(host) {
			t.Errorf("%s must be denied", host)
		}
	}

	allowed := []string{
		"pypi.org",
		"sub.local.example.com",
		"8.8.8.8",
		"2606:4700::1111",
		"[2606:4700::1111]",
	}
	for _, host := range allowed {
		if probeHostIsDenied(host) {
			t.Errorf("%s must be allowed", host)
		}
	}
}

func TestLocalDNSOptionOnlyRelaxesResolvedAddresses(t *testing.T) {
	loopback := net.ParseIP("127.0.0.1")
	if loopback == nil {
		t.Fatal("127.0.0.1 did not parse")
	}
	if !resolvedProbeIPIsDenied(loopback, false) {
		t.Error("loopback must be denied without the local DNS option")
	}
	if resolvedProbeIPIsDenied(loopback, true) {
		t.Error("the local DNS option must relax resolved addresses")
	}

	public := net.ParseIP("8.8.8.8")
	if public == nil {
		t.Fatal("8.8.8.8 did not parse")
	}
	if resolvedProbeIPIsDenied(public, false) {
		t.Error("public addresses must always be allowed")
	}
}

func TestLocalDNSOptionKeepsLocalHostNamesBlocked(t *testing.T) {
	if _, err := parseProbeURL("http://localhost:8080/"); err == nil {
		t.Error("localhost must stay blocked")
	}
	if _, err := parseProbeURL("http://127.0.0.1:8080/"); err == nil {
		t.Error("literal loopback IPs must stay blocked")
	}
}

func TestProbeRedirectTargetsAreRevalidated(t *testing.T) {
	base, err := url.Parse("https://pypi.org/simple/foo/")
	if err != nil {
		t.Fatal(err)
	}

	relative, err := parseProbeRedirect(base, "../bar/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if relative.String() != "https://pypi.org/simple/bar/index.html" {
		t.Errorf("relative redirect = %q", relative.String())
	}

	schemeRelative, err := parseProbeRedirect(base, "//files.example.com/x.whl")
	if err != nil {
		t.Fatal(err)
	}
	if schemeRelative.String() != "https://files.example.com/x.whl" {
		t.Errorf("scheme-relative redirect = %q", schemeRelative.String())
	}

	for _, location := range []string{"file:///etc/passwd", "http://localhost/x", "http://127.0.0.1/x"} {
		if _, err := parseProbeRedirect(base, location); err == nil {
			t.Errorf("redirect to %s must be rejected", location)
		}
	}
}

// startSocks5Mock serves one SOCKS5 CONNECT using remote name resolution.
func startSocks5Mock(t *testing.T) (proxyAddr string, seenTarget *string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	target := ""
	seenTarget = &target
	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		reader := bufio.NewReader(conn)
		greeting := make([]byte, 3)
		if _, readErr := io.ReadFull(reader, greeting); readErr != nil {
			return
		}
		if _, writeErr := conn.Write([]byte{0x05, 0x00}); writeErr != nil {
			return
		}
		request := make([]byte, 5)
		if _, readErr := io.ReadFull(reader, request); readErr != nil {
			return
		}
		nameLen := int(request[4])
		name := make([]byte, nameLen+2)
		if _, readErr := io.ReadFull(reader, name); readErr != nil {
			return
		}
		target = string(name[:nameLen])
		_, _ = conn.Write([]byte{0x05, 0x00, 0x00, 0x01, 127, 0, 0, 1, 0, 0})
	}()

	return listener.Addr().String(), seenTarget
}

func TestSocks5DialerSendsTheHostnameToTheProxy(t *testing.T) {
	proxyAddr, seenTarget := startSocks5Mock(t)
	proxyURL, err := url.Parse("socks5://" + proxyAddr)
	if err != nil {
		t.Fatal(err)
	}

	conn, err := dialSocks(context.Background(), proxyURL, "example.com:443")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	// The mock records the hostname it received; remote resolution means
	// the destination name travels to the proxy verbatim.
	deadline := time.Now().Add(2 * time.Second)
	for *seenTarget == "" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if *seenTarget != "example.com" {
		t.Errorf("proxy saw target %q, want example.com", *seenTarget)
	}
}

func TestSocks4DialerRequiresAnIPv4TargetUnderPlainSocks4(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr == nil {
			_ = conn.Close()
		}
	}()

	proxyURL, err := url.Parse("socks4://" + listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dialSocks(context.Background(), proxyURL, "example.com:443"); err == nil {
		t.Error("socks4 must reject a hostname target")
	}

	// SOCKS4a accepts the hostname; a closed proxy must still fail the
	// dial rather than resolving locally.
	proxyURL4a, err := url.Parse("socks4a://" + listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	_ = listener.Close()
	if _, err := dialSocks(context.Background(), proxyURL4a, "example.com:443"); err == nil {
		t.Error("a closed proxy must fail the dial")
	}
}

func TestTransportPlanRoutesSocksThroughTheDialLevel(t *testing.T) {
	settings := proxy.NewSettings(proxy.SourceAppConfig, "socks5://127.0.0.1:1080", "", "", proxy.DefaultNoProxyValue)
	plan, err := newTransportPlan(&settings)
	if err != nil {
		t.Fatal(err)
	}
	if plan.socks == nil {
		t.Fatal("socks all-proxy must tunnel at the dial level")
	}
	if plan.httpProxy != nil || plan.httpsProxy != nil {
		t.Error("per-scheme proxies must not be consulted when the all proxy is socks")
	}

	request := mustRequest(t, "http://example.com/pkg.zip")
	if proxied, err := plan.proxyFunc(request); err != nil || proxied != nil {
		t.Errorf("proxyFunc = %v err = %v, want nil (dial level handles socks)", proxied, err)
	}
}

func TestTransportPlanAppliesHTTPFamilyPerScheme(t *testing.T) {
	settings := proxy.NewSettings(proxy.SourceEnvironment, "", "http://http-proxy:8080", "http://https-proxy:8443", "")
	plan, err := newTransportPlan(&settings)
	if err != nil {
		t.Fatal(err)
	}
	if plan.httpProxy == nil || plan.httpProxy.Host != "http-proxy:8080" {
		t.Errorf("http slot = %v", plan.httpProxy)
	}
	if plan.httpsProxy == nil || plan.httpsProxy.Host != "https-proxy:8443" {
		t.Errorf("https slot = %v", plan.httpsProxy)
	}

	proxied, err := plan.proxyFunc(mustRequest(t, "https://example.com/pkg.zip"))
	if err != nil || proxied == nil || proxied.Host != "https-proxy:8443" {
		t.Errorf("https request proxied through %v (err=%v)", proxied, err)
	}
}

func TestTransportPlanHonorsTheNoProxyList(t *testing.T) {
	settings := proxy.NewSettings(proxy.SourceAppConfig, "", "http://proxy:8080", "http://proxy:8080", "localhost,127.0.0.0/8,.internal")
	plan, err := newTransportPlan(&settings)
	if err != nil {
		t.Fatal(err)
	}
	if !plan.excluded(mustURL(t, "http://127.0.0.1:61803/")) {
		t.Error("loopback within the CIDR entry must be excluded")
	}
	if !plan.excluded(mustURL(t, "http://printer.internal:80/")) {
		t.Error("the .internal suffix must be excluded")
	}
	if plan.excluded(mustURL(t, "https://pypi.org/simple/")) {
		t.Error("public hosts must use the proxy")
	}
}

func TestNoProxyMatcherWithBlankListAlwaysProxies(t *testing.T) {
	matcher := noProxyMatcher("")
	if matcher(mustURL(t, "http://localhost/")) {
		t.Error("an empty no-proxy list must never exclude")
	}
}

func TestRedirectLimitPolicy(t *testing.T) {
	request := mustRequest(t, "https://example.com/")
	if err := defaultRedirects(request, nil); err != nil {
		t.Errorf("the first redirect must be allowed: %v", err)
	}
	hops := make([]*http.Request, redirectLimit)
	for i := range hops {
		hops[i] = request
	}
	if err := defaultRedirects(request, hops); err == nil {
		t.Error("redirects beyond the limit must stop")
	}
	if err := httpsOnlyRedirects(request, hops); err == nil {
		t.Error("the HTTPS-only policy must stop beyond the limit too")
	}
}

func TestHTTPSOnlyRedirectPolicyRefusesPlainHTTPHops(t *testing.T) {
	request := mustRequest(t, "http://example.com/hop")
	if err := httpsOnlyRedirects(request, nil); err == nil {
		t.Error("a plain HTTP redirect target must be refused")
	}
	secure := mustRequest(t, "https://example.com/hop")
	if err := httpsOnlyRedirects(secure, nil); err != nil {
		t.Errorf("an HTTPS redirect target must be allowed: %v", err)
	}
}

func mustRequest(t *testing.T, raw string) *http.Request {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	return request
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}
