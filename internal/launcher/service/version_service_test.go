package service

import (
	"testing"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/network"
)

func TestLatestStableReleaseFiltersPrereleaseSuffixAndSelectsMaxSemver(t *testing.T) {
	releases := []network.GitHubRelease{
		{TagName: "v4.9.0"},
		{TagName: "v4.10.0-beta.1"},
		{TagName: "v4.10.0", Prerelease: true},
		{TagName: "v4.10.0"},
	}
	latest := latestStableRelease(releases)
	if latest == nil || latest.TagName != "v4.10.0" {
		t.Fatalf("latest = %+v, want v4.10.0", latest)
	}

	unordered := []network.GitHubRelease{
		{TagName: "v4.9.0"},
		{TagName: "V4.10.0"},
		{TagName: "4.2.0"},
	}
	if latest := latestStableRelease(unordered); latest == nil || latest.TagName != "V4.10.0" {
		t.Fatalf("unordered latest = %+v, want V4.10.0", latest)
	}

	if latest := latestStableRelease([]network.GitHubRelease{
		{TagName: "v5.0.0-rc.1"},
		{TagName: "v5.0.0", Prerelease: true},
		{TagName: "not-a-version"},
	}); latest != nil {
		t.Fatalf("prerelease-only set selected %+v", latest)
	}
}

func TestParseSemverVersionMatchesRustSemverRules(t *testing.T) {
	for _, input := range []string{"4.29.4", "v4.29.4", " V4.29.4 ", "v4.10.0-beta.1", "v4.10.0+build.1"} {
		if _, ok := parseSemverVersion(input); !ok {
			t.Errorf("parseSemverVersion(%q) rejected valid version", input)
		}
	}
	for _, input := range []string{"", "4.14", "custom-build", "vv4.29.4", "v4.29.4.1"} {
		if _, ok := parseSemverVersion(input); ok {
			t.Errorf("parseSemverVersion(%q) accepted invalid version", input)
		}
	}
}
