package download

import "testing"

func TestParseSHA256SumsHandlesStandardAndBinaryMarkers(t *testing.T) {
	content := `
9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08  node-v22.10.0-win-x64.zip
2c26b46b68ffc68ff99b453c1d30413413422d706483bfa0f98a5e886266e7ae *uv-x86_64-pc-windows-msvc.zip
not-a-digest  broken-entry
abc123  too-short
`
	sums := ParseSHA256Sums(content)
	if len(sums) != 2 {
		t.Fatalf("sums len = %d, want 2", len(sums))
	}
	digest, ok := SHA256FromSums(content, "node-v22.10.0-win-x64.zip")
	if !ok || digest != "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08" {
		t.Errorf("node digest = %q, ok = %v", digest, ok)
	}
	digest, ok = SHA256FromSums(content, "uv-x86_64-pc-windows-msvc.zip")
	if !ok || digest != "2c26b46b68ffc68ff99b453c1d30413413422d706483bfa0f98a5e886266e7ae" {
		t.Errorf("uv digest = %q, ok = %v", digest, ok)
	}
	if _, ok := SHA256FromSums(content, "missing.zip"); ok {
		t.Error("missing archive found a digest")
	}
}
