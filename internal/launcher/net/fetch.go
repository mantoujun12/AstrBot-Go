package net

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

// ErrHTTPSOnly rejects plain HTTP targets on an HTTPS-only client before
// any connection is attempted, mirroring the previous backend's builder
// error.
var ErrHTTPSOnly = errors.New("HTTPS-only mode: the target is not HTTPS")

// EnsureSuccessStatus turns a non-success response into the caller's error
// shape, carrying the status line as the detail.
func EnsureSuccessStatus(resp *http.Response, makeError func(detail string) error) error {
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	return makeError(resp.Status)
}

// SendGet issues a GET without a per-request timeout.
func SendGet(ctx context.Context, client *Client, rawURL string, acceptJSON bool) (*http.Response, error) {
	return SendGetOpt(ctx, client, rawURL, acceptJSON, 0)
}

// SendGetOpt issues a GET with an optional per-request total timeout,
// used for bounded downloads that must not hang while holding an instance
// guard. Redirects are followed manually (the API client disables
// automatic redirects) so callers see the same final response as before.
func SendGetOpt(ctx context.Context, client *Client, rawURL string, acceptJSON bool, timeout time.Duration) (*http.Response, error) {
	current := rawURL
	redirects := 0

	for {
		if client.HTTPSOnly && !isHTTPSURL(current) {
			return nil, ErrHTTPSOnly
		}

		requestCtx := ctx
		var cancel context.CancelFunc
		if timeout > 0 {
			requestCtx, cancel = context.WithTimeout(ctx, timeout)
			defer cancel()
		}
		request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, current, nil)
		if err != nil {
			return nil, err
		}
		request.Header.Set("User-Agent", UserAgent)
		if acceptJSON {
			request.Header.Set("Accept", "application/json")
		}

		resp, err := client.HTTP.Do(request)
		if err != nil {
			return nil, err
		}

		if !isRedirection(resp.StatusCode) || redirects >= redirectLimit {
			return resp, nil
		}
		location := resp.Header.Get("Location")
		base, _ := url.Parse(current)
		next := ""
		if location != "" && base != nil {
			if resolved, resolveErr := redirectTarget(base, location); resolveErr == nil {
				next = resolved.String()
			}
		}
		if next == "" {
			return resp, nil
		}
		_ = resp.Body.Close()
		current = next
		redirects++
	}
}

// FetchJSON fetches JSON from the URL and decodes it into T.
func FetchJSON[T any](ctx context.Context, client *Client, rawURL string) (T, error) {
	var result T
	resp, err := SendGet(ctx, client, rawURL, true)
	if err != nil {
		return result, apperr.Network(redact.Text(err.Error()))
	}
	defer func() { _ = resp.Body.Close() }()
	if err := EnsureSuccessStatus(resp, func(detail string) error { return apperr.Network(detail) }); err != nil {
		return result, err
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return result, apperr.Network(redact.Text(err.Error()))
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return result, apperr.Network("Failed to parse response: " + err.Error())
	}
	return result, nil
}

// FetchJSONChecked fetches JSON after validating the destination and every
// redirect hop.
func FetchJSONChecked[T any](ctx context.Context, client *Client, rawURL string, allowLocalDNS bool) (T, error) {
	var result T
	parsed, err := validateProbeURL(ctx, rawURL, allowLocalDNS)
	if err != nil {
		return result, err
	}
	resp, err := probeGet(ctx, client, parsed, allowLocalDNS)
	if err != nil {
		return result, err
	}
	defer func() { _ = resp.Body.Close() }()
	if err := EnsureSuccessStatus(resp, func(detail string) error {
		return apperr.NetworkWithURL(rawURL, detail)
	}); err != nil {
		return result, err
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return result, apperr.NetworkWithURL(rawURL, err.Error())
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return result, apperr.Network("Failed to parse response: " + err.Error())
	}
	return result, nil
}

// CheckURL reports whether the URL is reachable (HTTP GET returns a
// success status).
func CheckURL(ctx context.Context, client *Client, rawURL string) error {
	resp, err := SendGet(ctx, client, rawURL, false)
	if err != nil {
		return apperr.NetworkWithURL(rawURL, err.Error())
	}
	defer func() { _ = resp.Body.Close() }()
	return EnsureSuccessStatus(resp, func(detail string) error {
		return apperr.NetworkWithURL(rawURL, detail)
	})
}

func isHTTPSURL(raw string) bool {
	parsed, err := url.Parse(raw)
	return err == nil && parsed.Scheme == "https"
}
