package updater

import "testing"

func TestPickArtifactMatchesPlatformAndArch(t *testing.T) {
	arts := []artifact{
		{Filename: "other.exe", Platform: "linux", Arch: "amd64"},
		{Filename: "portable.exe", Platform: "windows", Arch: "amd64"},
	}
	got, ok := pickArtifact(arts, "windows", "amd64")
	if !ok || got.Filename != "portable.exe" {
		t.Fatalf("pickArtifact = %+v, ok=%v", got, ok)
	}
	if _, ok := pickArtifact(arts, "darwin", "arm64"); ok {
		t.Fatal("unexpected artifact for darwin/arm64")
	}
}

func TestWrapProxyHandlesTrailingSlash(t *testing.T) {
	if got := wrapProxy("", "https://github.com/a/latest.json"); got != "https://github.com/a/latest.json" {
		t.Fatalf("empty proxy changed url: %q", got)
	}
	want := "https://gh-proxy.example/https://github.com/a/latest.json"
	if got := wrapProxy("https://gh-proxy.example/", "https://github.com/a/latest.json"); got != want {
		t.Fatalf("wrapped url = %q, want %q", got, want)
	}
}
