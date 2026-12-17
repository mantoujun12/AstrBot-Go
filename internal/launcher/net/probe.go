package net

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/i18n"
)

// ProbeStage selects which measurement a connectivity probe runs.
type ProbeStage string

const (
	ProbeStageBoth    ProbeStage = "both"
	ProbeStageLatency ProbeStage = "latency"
	ProbeStageSpeed   ProbeStage = "speed"
)

// Valid reports whether the stage is one of the known tags.
func (s ProbeStage) Valid() bool {
	return s == ProbeStageBoth || s == ProbeStageLatency || s == ProbeStageSpeed
}

// ProbeResult carries a connectivity measurement.
type ProbeResult struct {
	LatencyMs uint64   `json:"latency_ms"`
	SpeedBps  *float64 `json:"speed_bps"`
	Bytes     uint64   `json:"bytes"`
}

// resolveLookup is the DNS seam for probe validation.
var resolveLookup = func(ctx context.Context, host string) ([]net.IPAddr, error) {
	return net.DefaultResolver.LookupIPAddr(ctx, host)
}

// redirectTarget resolves a Location header against the URL that produced it.
func redirectTarget(current *url.URL, location string) (*url.URL, error) {
	return current.Parse(strings.TrimSpace(location))
}

// parseProbeURL parses a probe URL, rejecting non-HTTP schemes, missing
// hosts, and local host names.
func parseProbeURL(raw string) (*url.URL, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, apperr.NetworkWithURL(raw, i18n.Current().ProbeTargetInvalid(err.Error()))
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, apperr.NetworkWithURL(raw, i18n.Current().ProbeSchemeUnsupported())
	}
	host := parsed.Hostname()
	if host == "" {
		return nil, apperr.NetworkWithURL(raw, i18n.Current().ProbeHostMissing())
	}
	if probeHostIsDenied(host) {
		return nil, apperr.NetworkWithURL(raw, i18n.Current().ProbeTargetDenied())
	}
	return parsed, nil
}

// probeHostIsDenied rejects host names and IP literals that point at local
// or internal networks.
func probeHostIsDenied(host string) bool {
	host = strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(host, "["), "]"), ".")
	if ip := net.ParseIP(host); ip != nil {
		return probeIPIsDenied(ip)
	}

	lowered := strings.ToLower(host)
	return lowered == "" ||
		lowered == "localhost" ||
		strings.HasSuffix(lowered, ".localhost") ||
		strings.HasSuffix(lowered, ".local") ||
		strings.HasSuffix(lowered, ".internal")
}

// ipv4IsReserved rejects IPv4 ranges that must not be reachable from a
// connectivity probe.
func ipv4IsReserved(ip net.IP) bool {
	octets := ip.To4()
	if octets == nil {
		return false
	}
	// 0.0.0.0/8 ("this network") is reserved; only the exact unspecified
	// address is caught by IsUnspecified, and 0.0.0.1 routes to loopback on
	// Linux, so the whole range must be rejected here.
	thisNetwork := octets[0] == 0
	carrierGradeNat := octets[0] == 100 && octets[1] >= 64 && octets[1] <= 127
	reserved := (octets[0] == 192 && octets[1] == 0 && octets[2] == 0) ||
		(octets[0] == 198 && (octets[1] == 18 || octets[1] == 19)) ||
		octets[0] >= 240
	documentation := (octets[0] == 192 && octets[1] == 0 && octets[2] == 2) ||
		(octets[0] == 198 && octets[1] == 51 && octets[2] == 100) ||
		(octets[0] == 203 && octets[1] == 0 && octets[2] == 113)
	return thisNetwork || carrierGradeNat || reserved || documentation
}

// probeIPIsDenied rejects loopback, private, link-local, multicast,
// unspecified, and broadcast addresses.
func probeIPIsDenied(ip net.IP) bool {
	if ip.To4() != nil {
		broadcast := ip.Equal(net.IPv4bcast)
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
			ip.IsMulticast() || ip.IsUnspecified() || broadcast ||
			ipv4IsReserved(ip)
	}

	segments := ip.To16()
	if segments == nil {
		return false
	}
	multicast := (binaryUint16(segments[0], segments[1]) & 0xff00) == 0xff00
	uniqueLocal := (binaryUint16(segments[0], segments[1]) & 0xfe00) == 0xfc00
	linkLocal := (binaryUint16(segments[0], segments[1]) & 0xffc0) == 0xfe80
	if ip.IsLoopback() || ip.IsUnspecified() || multicast || uniqueLocal || linkLocal {
		return true
	}
	// IPv4-mapped addresses such as ::ffff:127.0.0.1 must follow IPv4 rules.
	if isIPv4Mapped(segments) {
		mapped := net.IPv4(segments[12], segments[13], segments[14], segments[15])
		return probeIPIsDenied(mapped)
	}
	return false
}

func isIPv4Mapped(segments []byte) bool {
	for i := range 10 {
		if segments[i] != 0 {
			return false
		}
	}
	return segments[10] == 0xff && segments[11] == 0xff
}

func binaryUint16(high, low byte) uint16 {
	return uint16(high)<<8 | uint16(low)
}

// resolvedProbeIPIsDenied: local DNS redirection is opt-in and only
// relaxes the address check for hostnames; literal local IPs and local
// host names stay blocked.
func resolvedProbeIPIsDenied(ip net.IP, allowLocalDNS bool) bool {
	return !allowLocalDNS && probeIPIsDenied(ip)
}

// validateProbeURL validates a probe destination, including every address
// its host resolves to.
func validateProbeURL(ctx context.Context, raw string, allowLocalDNS bool) (*url.URL, error) {
	parsed, err := parseProbeURL(raw)
	if err != nil {
		return nil, err
	}
	host := parsed.Hostname()
	if net.ParseIP(host) != nil {
		return parsed, nil
	}

	addresses, err := resolveLookup(ctx, host)
	if err != nil {
		return nil, apperr.NetworkWithURL(raw, i18n.Current().ProbeResolveFailed(err.Error()))
	}
	if len(addresses) == 0 {
		return nil, apperr.NetworkWithURL(raw, i18n.Current().ProbeUnresolvable())
	}
	for _, address := range addresses {
		if resolvedProbeIPIsDenied(address.IP, allowLocalDNS) {
			return nil, apperr.NetworkWithURL(raw, i18n.Current().ProbeTargetDenied())
		}
	}
	return parsed, nil
}

// parseProbeRedirect resolves and validates a redirect target before it is
// requested.
func parseProbeRedirect(base *url.URL, location string) (*url.URL, error) {
	target, err := redirectTarget(base, location)
	if err != nil {
		return nil, apperr.NetworkWithURL(base.String(), i18n.Current().ProbeRedirectInvalid())
	}
	return parseProbeURL(target.String())
}

// probeGet follows redirects manually so every hop passes the destination
// policy. It relies on clients built by BuildHTTPClientWithProxy, which
// disable automatic redirects.
func probeGet(ctx context.Context, client *Client, target *url.URL, allowLocalDNS bool) (*http.Response, error) {
	current := target
	redirects := 0

	for {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, current.String(), nil)
		if err != nil {
			return nil, apperr.NetworkWithURL(current.String(), err.Error())
		}
		probeHeaders(request)
		resp, err := client.HTTP.Do(request)
		if err != nil {
			return nil, apperr.NetworkWithURL(current.String(), err.Error())
		}

		if !isRedirection(resp.StatusCode) {
			return resp, nil
		}
		location := resp.Header.Get("Location")
		_ = resp.Body.Close()
		if location == "" {
			return nil, apperr.NetworkWithURL(current.String(), i18n.Current().ProbeRedirectInvalid())
		}
		if redirects >= probeMaxRedirects {
			return nil, apperr.NetworkWithURL(current.String(), i18n.Current().ProbeTooManyRedirects())
		}

		next, err := parseProbeRedirect(current, location)
		if err != nil {
			return nil, err
		}
		current, err = validateProbeURL(ctx, next.String(), allowLocalDNS)
		if err != nil {
			return nil, err
		}
		redirects++
	}
}

func probeHeaders(request *http.Request) {
	request.Header.Set("User-Agent", UserAgent)
	// Disable transparent compression so byte counts stay comparable.
	request.Header.Set("Accept-Encoding", "identity")
}

func isRedirection(status int) bool {
	return status >= 300 && status < 400
}

// ProbeEndpoint measures time-to-first-body-byte and, optionally,
// sustained transfer speed.
func ProbeEndpoint(ctx context.Context, client *Client, rawURL string, stage ProbeStage, allowLocalDNS bool) (ProbeResult, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	parsed, err := validateProbeURL(ctx, rawURL, allowLocalDNS)
	if err != nil {
		return ProbeResult{}, err
	}
	started := time.Now()
	resp, err := probeGet(ctx, client, parsed, allowLocalDNS)
	if err != nil {
		return ProbeResult{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if err := EnsureSuccessStatus(resp, func(detail string) error {
		return apperr.NetworkWithURL(rawURL, detail)
	}); err != nil {
		return ProbeResult{}, err
	}

	reader := bufio.NewReader(resp.Body)
	// Start sampling before the first chunk so its bytes count toward the
	// speed.
	speedStarted := time.Now()
	buffer := make([]byte, 32*1024)
	first, firstErr := reader.Read(buffer)
	if firstErr != nil && first <= 0 {
		return ProbeResult{}, apperr.NetworkWithURL(rawURL, firstErr.Error())
	}
	latencyMs := elapsedMs(time.Since(started))

	bytes := uint64(first)
	if stage == ProbeStageLatency {
		return ProbeResult{LatencyMs: latencyMs, Bytes: bytes}, nil
	}

	deadline := speedStarted.Add(probeSpeedBudget)
	closeTimer := time.AfterFunc(time.Until(deadline), func() { _ = resp.Body.Close() })
	defer closeTimer.Stop()
	for bytes < probeMaxBytes {
		if time.Until(deadline) <= 0 {
			break
		}
		read, readErr := reader.Read(buffer)
		bytes += uint64(read)
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			if !time.Now().Before(deadline) {
				break
			}
			return ProbeResult{}, apperr.NetworkWithURL(rawURL, readErr.Error())
		}
	}

	speed, valid := computeSpeedBps(bytes, time.Since(speedStarted))
	if !valid {
		return ProbeResult{LatencyMs: latencyMs, Bytes: bytes}, nil
	}
	return ProbeResult{LatencyMs: latencyMs, SpeedBps: &speed, Bytes: bytes}, nil
}

// FetchProbeBody fetches the beginning of a response body, returning
// time-to-first-byte.
func FetchProbeBody(ctx context.Context, client *Client, rawURL string, limit int, allowLocalDNS bool) (uint64, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	parsed, err := validateProbeURL(ctx, rawURL, allowLocalDNS)
	if err != nil {
		return 0, nil, err
	}
	started := time.Now()
	resp, err := probeGet(ctx, client, parsed, allowLocalDNS)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if err := EnsureSuccessStatus(resp, func(detail string) error {
		return apperr.NetworkWithURL(rawURL, detail)
	}); err != nil {
		return 0, nil, err
	}

	reader := bufio.NewReader(resp.Body)
	buffer := make([]byte, 32*1024)
	first, firstErr := reader.Read(buffer)
	if firstErr != nil && first <= 0 {
		return 0, nil, apperr.NetworkWithURL(rawURL, firstErr.Error())
	}
	latencyMs := elapsedMs(time.Since(started))

	body := make([]byte, 0, min(limit, pypiIndexMaxBytes))
	if first > 0 {
		take := min(first, limit)
		body = append(body, buffer[:take]...)
	}

	for len(body) < limit {
		read, readErr := reader.Read(buffer)
		if read > 0 {
			take := min(read, limit-len(body))
			body = append(body, buffer[:take]...)
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			if isDeadlineExceeded(readErr) && time.Since(started) >= probeTimeout {
				break
			}
			return 0, nil, apperr.NetworkWithURL(rawURL, readErr.Error())
		}
	}

	return latencyMs, body, nil
}

// ProbePypi measures a PyPI source using a real wheel when the index page
// exposes one.
func ProbePypi(ctx context.Context, client *Client, indexURL string, stage ProbeStage, allowLocalDNS bool) (ProbeResult, error) {
	if stage == ProbeStageLatency {
		return ProbeEndpoint(ctx, client, indexURL, ProbeStageLatency, allowLocalDNS)
	}

	indexLatency, body, err := FetchProbeBody(ctx, client, indexURL, pypiIndexMaxBytes, allowLocalDNS)
	if err != nil {
		return ProbeResult{}, err
	}

	result := ProbeResult{LatencyMs: indexLatency}
	probed := false
	if href, found := extractWheelURL(string(body)); found {
		if parsed, parseErr := url.Parse(indexURL); parseErr == nil {
			if resolved, resolveErr := parsed.Parse(href); resolveErr == nil {
				wheel, wheelErr := ProbeEndpoint(ctx, client, resolved.String(), ProbeStageSpeed, allowLocalDNS)
				if wheelErr != nil {
					// The wheel may be unreachable; the index page still
					// measures the source.
					result, err = ProbeEndpoint(ctx, client, indexURL, ProbeStageSpeed, allowLocalDNS)
				} else {
					result = wheel
				}
				probed = true
			}
		}
	}
	if err != nil {
		return ProbeResult{}, err
	}
	if !probed {
		result, err = ProbeEndpoint(ctx, client, indexURL, ProbeStageSpeed, allowLocalDNS)
		if err != nil {
			return ProbeResult{}, err
		}
	}

	if stage != ProbeStageBoth {
		result.LatencyMs = 0
	}
	return result, nil
}

// extractWheelURL picks the archive link from a PyPI index page,
// preferring the universal wheel and falling back to the first wheel.
func extractWheelURL(html string) (string, bool) {
	fallback := ""

	for _, marker := range []string{`href="`, `href='`} {
		quote := marker[len(marker)-1]
		rest := html
		for {
			start := strings.Index(rest, marker)
			if start < 0 {
				break
			}
			fragment := rest[start+len(marker):]
			end := strings.IndexByte(fragment, quote)
			if end < 0 {
				break
			}
			href := strings.TrimSpace(fragment[:end])
			if strings.Contains(href, ".whl") {
				if strings.Contains(href, "-py3-none-any.whl") {
					return href, true
				}
				if fallback == "" {
					fallback = href
				}
			}
			rest = fragment[end+1:]
		}
	}

	return fallback, fallback != ""
}

// computeSpeedBps returns bytes per second for a sample, or false for
// samples too small or too fast to be meaningful.
func computeSpeedBps(bytes uint64, elapsed time.Duration) (float64, bool) {
	if bytes < probeMinSpeed || elapsed < probeMinSpeedDuration {
		return 0, false
	}
	return float64(bytes) / elapsed.Seconds(), true
}

func elapsedMs(elapsed time.Duration) uint64 {
	value := elapsed.Milliseconds()
	if value < 0 {
		return 0
	}
	return uint64(value)
}

func isDeadlineExceeded(err error) bool {
	if err == nil {
		return false
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) || strings.Contains(err.Error(), "i/o timeout")
}
