//go:build windows

package proxy

import "testing"

func TestParseWindowsProxyServerBareAddress(t *testing.T) {
	settings := parseWindowsProxyServer("proxy.example:8080")
	if settings.HTTPProxy != "http://proxy.example:8080" {
		t.Errorf("http slot = %q", settings.HTTPProxy)
	}
	if settings.HTTPSProxy != "http://proxy.example:8080" {
		t.Errorf("https slot = %q", settings.HTTPSProxy)
	}
	if settings.AllProxy != "" {
		t.Errorf("all slot = %q, want empty", settings.AllProxy)
	}

	socks := parseWindowsProxyServer("socks5://127.0.0.1:1080")
	if socks.AllProxy != "socks5://127.0.0.1:1080" {
		t.Errorf("all slot = %q", socks.AllProxy)
	}
	if socks.HTTPProxy != "" || socks.HTTPSProxy != "" {
		t.Errorf("socks leaked into per-scheme slots: %+v", socks)
	}
}

func TestParseWindowsProxyServerSegments(t *testing.T) {
	settings := parseWindowsProxyServer("http=http-proxy:80;https=https-proxy:443;socks=socks5://127.0.0.1:1080")
	if settings.HTTPProxy != "http://http-proxy:80" {
		t.Errorf("http slot = %q", settings.HTTPProxy)
	}
	if settings.HTTPSProxy != "http://https-proxy:443" {
		t.Errorf("https slot = %q", settings.HTTPSProxy)
	}
	if settings.AllProxy != "socks5://127.0.0.1:1080" {
		t.Errorf("all slot = %q", settings.AllProxy)
	}
}

func TestParseWindowsProxyServerSkipsUnknownKeysAndSchemes(t *testing.T) {
	settings := parseWindowsProxyServer("ftp=ftp-proxy:21;http=http-proxy:80;garbage")
	if settings.HTTPProxy != "http://http-proxy:80" {
		t.Errorf("http slot = %q", settings.HTTPProxy)
	}
	if settings.AllProxy != "" || settings.HTTPSProxy != "" {
		t.Errorf("unknown keys leaked: %+v", settings)
	}
}

func TestNormalizeNoProxyEntryMapsLocalMarker(t *testing.T) {
	if got := normalizeNoProxyEntry("<LOCAL>"); len(got) != 4 || got[0] != "localhost" || got[1] != "127.0.0.1" {
		t.Errorf("local marker = %v", got)
	}
	if got := normalizeNoProxyEntry("*.example.com"); len(got) != 1 || got[0] != ".example.com" {
		t.Errorf("wildcard = %v", got)
	}
	if got := normalizeNoProxyEntry("   "); got != nil {
		t.Errorf("blank entry = %v", got)
	}
}

func TestJoinNoProxyEntriesNormalizesAndDedupes(t *testing.T) {
	if got := joinNoProxyEntries([]string{" <local> ", "localhost", "*.example.com"}); got != "localhost,127.0.0.1,::1,.local,.example.com" {
		t.Errorf("joined = %q", got)
	}
}
