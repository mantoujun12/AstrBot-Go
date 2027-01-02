package service

import (
	"context"
	"fmt"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/github"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/net"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/network"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/proxy"
)

// NetworkService exposes the connectivity tests from the settings page.
type NetworkService struct{}

// ServiceStartup builds the shared API client from the stored proxy
// configuration, falling back to a default client when the settings are
// broken so the app keeps working.
func (s *NetworkService) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	network.InitAPIClient()
	return nil
}

// TestNetworkSource probes one configurable source. The URL is resolved
// through the shared client and validated against the local-destination
// policy; PyPI sources additionally measure a real wheel when the index
// page exposes one.
func (s *NetworkService) TestNetworkSource(ctx context.Context, kind network.NetworkSourceKind, value string, stage net.ProbeStage) (net.ProbeResult, error) {
	if !kind.Valid() {
		return net.ProbeResult{}, apperr.Other("Unknown network source: " + string(kind))
	}
	if !stage.Valid() {
		return net.ProbeResult{}, apperr.Other(fmt.Sprintf("Unknown probe stage %q", string(stage)))
	}

	cfg, err := config.LoadConfig()
	if err != nil {
		return net.ProbeResult{}, err
	}
	client := network.APIClient()
	allowLocalDNS := cfg.AllowLocalDnsProbe

	probeURL, err := network.SourceProbeURL(ctx, kind, value, &cfg, client, allowLocalDNS)
	if err != nil {
		return net.ProbeResult{}, err
	}

	if kind == network.SourcePypi {
		return net.ProbePypi(ctx, client, probeURL, stage, allowLocalDNS)
	}
	return net.ProbeEndpoint(ctx, client, probeURL, stage, allowLocalDNS)
}

// TestHttpProxy probes a candidate proxy configuration: a 1 MiB download
// through the proxy measures latency and speed, with a plain latency probe
// against baidu.com as the fallback when the download fails.
func (s *NetworkService) TestHttpProxy(ctx context.Context, proxyURL, proxyPort, proxyUsername, proxyPassword string) (net.ProbeResult, error) {
	if proxyPassword == "" {
		stored, err := config.LoadConfig()
		if err != nil {
			return net.ProbeResult{}, err
		}
		candidate := proxy.NewFields(proxyURL, proxyPort, proxyUsername, "")
		storedFields := proxy.NewFields(stored.ProxyURL, stored.ProxyPort, stored.ProxyUsername, "")
		proxyPassword, _ = resolveProxyPassword(candidate, storedFields, stored.EffectiveProxyPassword(), false)
	}
	fields := proxy.NewFields(proxyURL, proxyPort, proxyUsername, proxyPassword)
	settings, err := proxy.BuildSingleURLProxySettings(proxy.SourceAppConfig, fields, proxy.DefaultNoProxyValue)
	if err != nil {
		return net.ProbeResult{}, err
	}
	client, err := net.BuildHTTPClientWithProxy(settings)
	if err != nil {
		return net.ProbeResult{}, err
	}

	const speedURL = "https://speed.cloudflare.com/__down?bytes=1048576"
	result, err := net.ProbeEndpoint(ctx, client, speedURL, net.ProbeStageBoth, false)
	if err == nil {
		return result, nil
	}

	latency, latencyErr := net.ProbeEndpoint(ctx, client, "https://www.baidu.com", net.ProbeStageLatency, false)
	if latencyErr != nil {
		return net.ProbeResult{}, latencyErr
	}
	latency.SpeedBps = nil
	return latency, nil
}

// GitHubService exposes the AstrBot release list to the version page.
type GitHubService struct{}

// ServiceStartup loads the on-disk release cache so the first version list
// renders without a network round trip.
func (s *GitHubService) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	github.InitReleasesCache()
	return nil
}

// FetchReleases returns the AstrBot release list, refreshing the cache
// when it is missing or expired.
func (s *GitHubService) FetchReleases(ctx context.Context, forceRefresh bool) ([]network.GitHubRelease, error) {
	releases, err := github.FetchReleases(ctx, network.APIClient(), forceRefresh)
	if err == nil && releases == nil {
		// An empty list serializes as [] like the previous backend did,
		// never as null.
		releases = []network.GitHubRelease{}
	}
	return releases, err
}
