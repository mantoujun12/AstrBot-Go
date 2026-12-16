package component

import (
	"testing"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/network"
)

func TestParseVersionOutput(t *testing.T) {
	cases := []struct {
		raw, prefix, want string
		ok                bool
	}{
		{"Python 3.12.7\n", "Python ", "3.12.7", true},
		{"v22.11.0", "v", "22.11.0", true},
		{"uv 0.5.11", "uv ", "0.5.11", true},
		{"3.10.11", "Python ", "3.10.11", true},
		{"   ", "Python ", "", false},
		{"", "uv ", "", false},
	}
	for _, tc := range cases {
		got := ParseVersionOutput(tc.raw, tc.prefix)
		if tc.ok {
			if got == nil || *got != tc.want {
				t.Errorf("ParseVersionOutput(%q, %q) = %v, want %q", tc.raw, tc.prefix, got, tc.want)
			}
		} else if got != nil {
			t.Errorf("ParseVersionOutput(%q, %q) = %q, want nil", tc.raw, tc.prefix, *got)
		}
	}
}

func TestSelectPythonAssetInReleasesPicksNewestMatchingBuild(t *testing.T) {
	arch := "x86_64-pc-windows-msvc"
	releases := []network.GitHubRelease{
		{
			TagName: "20261124",
			Assets: []network.GitHubAsset{
				{Name: "cpython-3.14.0+20261124-" + arch + "-install_only_stripped.tar.gz"},
				{Name: "cpython-3.12.12+20261124-" + arch + "-install_only_stripped.tar.gz"},
				{Name: "cpython-3.12.12+20261124-aarch64-apple-darwin-install_only_stripped.tar.gz"},
			},
		},
		{
			TagName: "20261009",
			Assets: []network.GitHubAsset{
				{Name: "cpython-3.12.11+20261009-" + arch + "-install_only_stripped.tar.gz"},
			},
		},
	}
	asset, version, ok := selectPythonAssetInReleases(releases, "3.12", arch)
	if !ok || version != "3.12.12" || asset == nil || asset.Name != "cpython-3.12.12+20261124-"+arch+"-install_only_stripped.tar.gz" {
		t.Errorf("selected = %v, %q, %v", asset, version, ok)
	}
	if _, _, ok := selectPythonAssetInReleases(releases, "3.10", arch); ok {
		t.Error("missing 3.10 line resolved")
	}
	if _, _, ok := selectPythonAssetInReleases(releases, "3.13", arch); ok {
		t.Error("missing 3.13 line resolved")
	}

	names := []string{
		"SHA256SUMS",
		"cpython-3.13.1+20261124-" + arch + "-install_only_stripped.tar.gz",
		"cpython-3.12.12+20261124-" + arch + "-install_only_stripped.tar.gz",
	}
	if _, version, ok := selectPythonAssetInMirror(names, "3.12", arch); !ok || version != "3.12.12" {
		t.Errorf("mirror selection = %q, %v", version, ok)
	}
}

func TestSelectLatestLTSUsesFirstLTSIndexEntry(t *testing.T) {
	entries := []NodeVersionEntry{
		{Version: "v24.5.0", LTS: LtsField{IsLTS: false}},
		{Version: "v22.20.0", LTS: LtsField{IsLTS: true, Name: "Jod"}},
		{Version: "v22.19.0", LTS: LtsField{IsLTS: true, Name: "Jod"}},
	}
	if version, ok := SelectLatestLTS(entries); !ok || version != "v22.20.0" {
		t.Errorf("latest LTS = %q, %v", version, ok)
	}
	if _, ok := SelectLatestLTS(nil); ok {
		t.Error("empty index resolved an LTS version")
	}
}

func TestParseUVReleaseTagToleratesPrefixAndRejectsGarbage(t *testing.T) {
	for input, want := range map[string]string{"0.9.5": "0.9.5", "v0.9.5": "0.9.5", " 0.9.5 ": "0.9.5"} {
		if got, ok := parseUVReleaseTag(input); !ok || got != want {
			t.Errorf("parseUVReleaseTag(%q) = %q, %v", input, got, ok)
		}
	}
	for _, input := range []string{"latest", ""} {
		if _, ok := parseUVReleaseTag(input); ok {
			t.Errorf("parseUVReleaseTag(%q) accepted garbage", input)
		}
	}
}

func TestRequiresPython310SplitsAtFourteenSix(t *testing.T) {
	for version, want := range map[string]bool{
		"v4.14.6": true,
		"4.14.6":  true,
		"v4.14.7": false,
		"4.15.0":  false,
		"v3.9.1":  true,
		"4.14":    true,
		"4.15":    false,
		"4":       true,
		"5":       false,
	} {
		if got := requiresPython310(version); got != want {
			t.Errorf("requiresPython310(%q) = %v, want %v", version, got, want)
		}
	}
}

func TestUpdateCacheDecisionRespectsTTLAndForceRefresh(t *testing.T) {
	fresh := &CachedLatest{Version: "1.0.0", FetchedAtMs: 1000}
	if decision, version := decideCached(fresh, 1000+componentUpdateCacheTTLMs-1, false); decision != cacheFresh || version != "1.0.0" {
		t.Errorf("fresh decision = %v, %q", decision, version)
	}
	if decision, _ := decideCached(fresh, 1000+componentUpdateCacheTTLMs, false); decision != cacheStale {
		t.Errorf("expired decision = %v, want stale", decision)
	}
	if decision, _ := decideCached(fresh, 1001, true); decision != cacheStale {
		t.Errorf("forced decision = %v, want stale", decision)
	}
	if decision, _ := decideCached(nil, 1000, false); decision != cacheMiss {
		t.Errorf("missing decision = %v, want miss", decision)
	}
}

func TestVersionComparisonAndUpdateStates(t *testing.T) {
	cases := []struct {
		latest, installed string
		want              bool
		comparable        bool
	}{
		{"v22.11.0", "22.10.0", true, true},
		{"22.11.0", "v22.11.0", false, true},
		{"0.9.5", "0.9.4", true, true},
		{"garbage", "1.0.0", false, false},
		{"1.0.0", "custom-build", false, false},
	}
	for _, tc := range cases {
		newer, comparable := isNewer(tc.latest, tc.installed)
		if newer != tc.want || comparable != tc.comparable {
			t.Errorf("isNewer(%q, %q) = %v, %v; want %v, %v", tc.latest, tc.installed, newer, comparable, tc.want, tc.comparable)
		}
	}

	disabled := buildComponentUpdateInfo(ComponentNodejs, "nodejs", new("22.0.0"), nil)
	if disabled.State != UpdateDisabled || disabled.LatestVersion != nil || disabled.Error != nil {
		t.Errorf("disabled info = %+v", disabled)
	}
	failed := buildComponentUpdateInfo(ComponentNodejs, "nodejs", new("22.0.0"), &latestResolution{errMsg: "network unreachable"})
	if failed.State != UpdateError || failed.Error == nil || *failed.Error != "network unreachable" {
		t.Errorf("error info = %+v", failed)
	}
	available := buildComponentUpdateInfo(ComponentNodejs, "nodejs", new("22.10.0"), &latestResolution{ok: true, version: "v22.11.0"})
	if available.State != UpdateAvailable || available.LatestVersion == nil || *available.LatestVersion != "22.11.0" {
		t.Errorf("available info = %+v", available)
	}
	upToDate := buildComponentUpdateInfo(ComponentPython, runtimePy312, new("3.12.12"), &latestResolution{ok: true, version: "3.12.12"})
	if upToDate.State != UpdateUpToDate {
		t.Errorf("up-to-date state = %v", upToDate.State)
	}
	unknown := buildComponentUpdateInfo(ComponentUV, "uv", new("custom"), &latestResolution{ok: true, version: "0.9.5"})
	if unknown.State != UpdateUnknown {
		t.Errorf("unknown state = %v", unknown.State)
	}
}

func TestCmdQuotedLiteralRejectsQuotesAndLineBreaks(t *testing.T) {
	for _, value := range []string{"a\"b", "a\rb", "a\nb", "a\x00b"} {
		if _, err := cmdQuotedLiteral(value); err == nil {
			t.Errorf("cmdQuotedLiteral(%q) accepted unsafe value", value)
		}
	}
	got, err := cmdQuotedLiteral("https://registry.example/a%20b?flag=1&name=hi!")
	if err != nil {
		t.Fatal(err)
	}
	if got != "https://registry.example/a%%20b?flag=1&name=hi!" {
		t.Errorf("cmdQuotedLiteral = %q", got)
	}
}

func TestPS1SingleQuotedLiteralEscapesQuotes(t *testing.T) {
	if got := ps1SingleQuotedLiteral("a'‘’‚‛b"); got != "a''‘‘’’‚‚‛‛b" {
		t.Errorf("ps1SingleQuotedLiteral = %q", got)
	}
}
