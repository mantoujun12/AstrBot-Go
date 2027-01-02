package network

import (
	"testing"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
)

func TestJoinURLHandlesBothSlashDirections(t *testing.T) {
	if got := JoinURL("https://example.com/simple/", "/pip/"); got != "https://example.com/simple/pip/" {
		t.Errorf("JoinURL = %q", got)
	}
	if got := JoinURL("https://example.com/simple", "pip/"); got != "https://example.com/simple/pip/" {
		t.Errorf("JoinURL = %q", got)
	}
	if got := JoinURL("https://example.com", "index.json"); got != "https://example.com/index.json" {
		t.Errorf("JoinURL = %q", got)
	}
}

func TestNormalizeDefaultIndexAppendsSimpleOnce(t *testing.T) {
	if got := NormalizeDefaultIndex("https://mirror.example.com"); got != "https://mirror.example.com/simple" {
		t.Errorf("NormalizeDefaultIndex = %q", got)
	}
	if got := NormalizeDefaultIndex("https://mirror.example.com/simple/"); got != "https://mirror.example.com/simple" {
		t.Errorf("NormalizeDefaultIndex = %q", got)
	}
	if got := NormalizeDefaultIndex(""); got != "https://pypi.org/simple" {
		t.Errorf("NormalizeDefaultIndex = %q", got)
	}
}

func TestWrapWithProxyPrependsTrimmedPrefixOnlyWhenSet(t *testing.T) {
	if got := WrapWithProxy("https://proxy.example/", "https://example.com/a.zip"); got != "https://proxy.example/https://example.com/a.zip" {
		t.Errorf("WrapWithProxy = %q", got)
	}
	if got := WrapWithProxy("", "https://example.com/a.zip"); got != "https://example.com/a.zip" {
		t.Errorf("WrapWithProxy = %q", got)
	}
}

func TestNetworkSourceKindAcceptsFrontendTags(t *testing.T) {
	for _, kind := range []NetworkSourceKind{"github", "pypi", "nodejs", "npm", "python", "uv"} {
		if !kind.Valid() {
			t.Errorf("kind %s must be accepted", kind)
		}
	}
	if NetworkSourceKind("docker").Valid() {
		t.Error("unknown kinds must be rejected")
	}
}

func TestSourceArchiveURLsFallBackToDirectGitHub(t *testing.T) {
	cfg := config.DefaultAppConfig()
	cfg.GitHubProxy = "https://gh-proxy.example/"

	direct := "https://github.com/AstrBotDevs/AstrBot/archive/v4.0.0.zip"
	want := []string{
		"https://gh-proxy.example/" + direct,
		direct,
	}
	if got := AstrbotSourceArchiveURLs(&cfg, "v4.0.0"); len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("source archive chain = %v", got)
	}

	cfg.GitHubProxy = ""
	if got := AstrbotSourceArchiveURLs(&cfg, "v4.0.0"); len(got) != 1 || got[0] != direct {
		t.Errorf("chain without proxy = %v", got)
	}
}

func TestUvDownloadURLsOrderMirrorProxyAndDirect(t *testing.T) {
	cfg := config.DefaultAppConfig()
	cfg.GitHubProxy = "https://gh-proxy.example"
	cfg.UvMirror = "https://uv-mirror.example/releases"
	archive := "uv-x86_64-pc-windows-msvc.zip"

	want := []string{
		"https://uv-mirror.example/releases/" + archive,
		"https://gh-proxy.example/https://github.com/astral-sh/uv/releases/latest/download/" + archive,
		"https://github.com/astral-sh/uv/releases/latest/download/" + archive,
	}
	got := UvDownloadURLs(&cfg, archive)
	if len(got) != 3 {
		t.Fatalf("uv chain = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("uv chain[%d] = %q, want %q", i, got[i], want[i])
		}
	}

	// Without mirror and proxy the chain collapses to the direct URL, and
	// the checksum chain follows the same order.
	cfg.GitHubProxy = ""
	cfg.UvMirror = ""
	collapsed := []string{"https://github.com/astral-sh/uv/releases/latest/download/" + archive}
	if got := UvDownloadURLs(&cfg, archive); len(got) != 1 || got[0] != collapsed[0] {
		t.Errorf("collapsed chain = %v", got)
	}
	if got := UvChecksumURLs(&cfg); len(got) != 1 || got[0] != "https://github.com/astral-sh/uv/releases/latest/download/sha256.sum" {
		t.Errorf("checksum chain = %v", got)
	}
}

func TestAstrbotDashboardArchiveURLsOrderRegistryProxyAndDirect(t *testing.T) {
	cfg := config.DefaultAppConfig()
	cfg.GitHubProxy = "https://gh-proxy.example/"
	tag := "v4.0.0"
	registry := "https://astrbot-registry.soulter.top/download/astrbot-dashboard/" + tag + "/dist.zip"
	direct := "https://github.com/AstrBotDevs/AstrBot/releases/download/" + tag + "/AstrBot-" + tag + "-dashboard.zip"

	want := []string{registry, "https://gh-proxy.example/" + direct, direct}
	got := AstrbotDashboardArchiveURLs(&cfg, tag)
	if len(got) != len(want) {
		t.Fatalf("dashboard chain = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("dashboard chain[%d] = %q, want %q", i, got[i], want[i])
		}
	}

	cfg.GitHubProxy = ""
	if got := AstrbotDashboardArchiveURLs(&cfg, tag); len(got) != 2 || got[0] != registry || got[1] != direct {
		t.Errorf("dashboard chain without proxy = %v", got)
	}
}

func TestNodejsDownloadRootsDedupeTheOfficialMirror(t *testing.T) {
	cfg := config.DefaultAppConfig()
	if got := NodejsDownloadRoots(&cfg); len(got) != 1 || got[0] != "https://nodejs.org/dist" {
		t.Errorf("default roots = %v", got)
	}

	cfg.NodejsMirror = "https://npmmirror.com/mirrors/node/"
	roots := NodejsDownloadRoots(&cfg)
	if len(roots) != 2 || roots[0] != "https://npmmirror.com/mirrors/node" || roots[1] != "https://nodejs.org/dist" {
		t.Errorf("mirror roots = %v", roots)
	}
}

func TestPythonBuildStandaloneURLsDeriveTheReleaseTag(t *testing.T) {
	asset := "cpython-3.12.16+20261124-x86_64-pc-windows-msvc-install_only_stripped.tar.gz"
	if tag, ok := PythonBuildStandaloneReleaseTag(asset); !ok || tag != "20261124" {
		t.Errorf("release tag = %q (ok=%v)", tag, ok)
	}
	want := "https://github.com/astral-sh/python-build-standalone/releases/download/20261124/cpython-3.12.16%2B20261124-x86_64-pc-windows-msvc-install_only_stripped.tar.gz"
	if got, ok := PythonBuildStandaloneAssetURL(asset); !ok || got != want {
		t.Errorf("asset URL = %q (ok=%v)", got, ok)
	}
	if _, ok := PythonBuildStandaloneReleaseTag("README.txt"); ok {
		t.Error("non-asset names must not yield a release tag")
	}
}

func TestProbeURLsForGitHubAndPypiNeedNoNetwork(t *testing.T) {
	cfg := config.DefaultAppConfig()

	githubURL, err := SourceProbeURL(nil, SourceGitHub, "", &cfg, nil, false)
	if err != nil || githubURL != githubProbeURL {
		t.Errorf("github probe URL = %q err = %v", githubURL, err)
	}
	pypiURL, err := SourceProbeURL(nil, SourcePypi, "", &cfg, nil, false)
	if err != nil || pypiURL != "https://pypi.org/simple/pip/" {
		t.Errorf("default pypi probe URL = %q err = %v", pypiURL, err)
	}
	mirrorURL, err := SourceProbeURL(nil, SourcePypi, "https://mirror.example.com/simple/", &cfg, nil, false)
	if err != nil || mirrorURL != "https://mirror.example.com/simple/pip/" {
		t.Errorf("mirror pypi probe URL = %q err = %v", mirrorURL, err)
	}
}

func TestNodeProbeURLTargetsArchive(t *testing.T) {
	entries := []nodeIndexEntry{
		{Version: "v24.0.0-rc.1"},
		{Version: "v22.9.0"},
		{Version: "v22.10.0"},
		{Version: "garbage"},
	}

	version, found := latestStableNodeVersion(entries)
	if !found || version != "22.10.0" {
		t.Fatalf("latest stable node = %q (found=%v)", version, found)
	}
	if _, found := latestStableNodeVersion(nil); found {
		t.Error("an empty index must not yield a version")
	}
}

func TestNpmProbeURLTargetsTarball(t *testing.T) {
	if got := npmTarballURL("https://npm.example.com/", "3.5.17"); got != "https://npm.example.com/vue/-/vue-3.5.17.tgz" {
		t.Errorf("npm tarball URL = %q", got)
	}
}

func TestPythonProbeSelectsStableAssetAndBuildsURL(t *testing.T) {
	linuxAssetName := "cpython-3.13.1+20260101-x86_64-unknown-linux-gnu-install_only_stripped.tar.gz"
	asset := func(name string) GitHubAsset {
		return GitHubAsset{
			Name:               name,
			BrowserDownloadURL: "https://github.com/astral-sh/python-build-standalone/releases/download/20260101/" + name,
			Size:               1,
		}
	}
	release := func(prerelease bool, assets ...GitHubAsset) GitHubRelease {
		return GitHubRelease{
			TagName:    "20260101",
			Name:       "20260101",
			Prerelease: prerelease,
			Assets:     assets,
		}
	}
	releases := []GitHubRelease{
		release(true, asset("cpython-3.14.0+20260101-x86_64-unknown-linux-gnu-install_only_stripped.tar.gz")),
		release(false, asset("cpython-3.13.1+20260101-aarch64-apple-darwin-install_only.tar.gz")),
		release(false, asset(linuxAssetName)),
	}

	selected := selectPythonProbeAsset(releases, "x86_64-unknown-linux-gnu")
	if selected == nil || selected.Name != linuxAssetName {
		t.Fatalf("selected asset = %+v", selected)
	}
	if selectPythonProbeAsset(releases, "aarch64-apple-darwin") != nil {
		t.Error("a flavor mismatch must not select an asset")
	}

	cfg := config.DefaultAppConfig()
	cfg.GitHubProxy = "https://gh-proxy.com/"
	if got := pythonProbeAssetURL(&cfg, "", selected); got != "https://gh-proxy.com/"+selected.BrowserDownloadURL {
		t.Errorf("proxied asset URL = %q", got)
	}
	if got := pythonProbeAssetURL(&cfg, "https://mirror.example.com/LatestRelease/", selected); got != "https://mirror.example.com/LatestRelease/"+linuxAssetName {
		t.Errorf("mirror asset URL = %q", got)
	}
}

func TestClientFallbackChainPrefersConfiguredProxy(t *testing.T) {
	cfg := config.DefaultAppConfig()
	cfg.ProxyURL = "http://configured-proxy:8080"

	settings, err := ProxySettings(&cfg)
	if err != nil {
		t.Fatal(err)
	}
	if settings == nil || settings.HTTPProxy != "http://configured-proxy:8080" {
		t.Fatalf("resolved settings = %+v", settings)
	}

	cfg.ProxyURL = ""
	// With no configured proxy the chain falls through to the environment
	// and system layers, which may both be empty.
	_, err = ProxySettings(&cfg)
	if err != nil {
		t.Fatalf("empty configured proxy must resolve without error: %v", err)
	}
}
