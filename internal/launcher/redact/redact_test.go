package redact

import "testing"

func TestPathNameKeepsOnlyTheFinalComponent(t *testing.T) {
	if got := PathName("/home/alice/secret.zip"); got != "secret.zip" {
		t.Errorf("PathName = %q", got)
	}
	if got := PathName("relative/dir/file.txt"); got != "file.txt" {
		t.Errorf("PathName = %q", got)
	}
	if got := PathName(""); got != unknownPath {
		t.Errorf("PathName = %q", got)
	}
}

func TestURLsDropCredentialsQueryAndFragment(t *testing.T) {
	if got := URLForLog("https://alice:secret@example.com/api/file.zip?token=abc#frag"); got != "https://example.com/api/file.zip" {
		t.Errorf("URLForLog = %q", got)
	}
	if got := URLForLog("not a url"); got != invalidURL {
		t.Errorf("URLForLog = %q", got)
	}
}

func TestTextRedactsEmbeddedURLs(t *testing.T) {
	if got := Text("download failed at https://mirror.example/pkg.zip?token=secret"); got != "download failed at https://mirror.example/pkg.zip" {
		t.Errorf("Text = %q", got)
	}
}

func TestTextDropsValuesAfterThePasswordLabel(t *testing.T) {
	const line = "AstrBot started. Initial password: hunter2\nnext line\n"
	got := Text(line)
	if want := "AstrBot started. Initial password: [redacted]\nnext line\n"; got != want {
		t.Errorf("Text = %q, want %q", got, want)
	}
}

func TestTextRedactsURLOnThePasswordLine(t *testing.T) {
	const line = "see https://example.com/login?token=x Initial password: pw"
	got := Text(line)
	if want := "see https://example.com/login Initial password: [redacted]"; got != want {
		t.Errorf("Text = %q, want %q", got, want)
	}
}
