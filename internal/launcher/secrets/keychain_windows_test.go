//go:build windows

package secrets

import (
	"bytes"
	"testing"
)

func TestCredentialBlobEncodesNonBMPAsUTF16LE(t *testing.T) {
	got := encodeCredentialBlob("🔒")
	want := []byte{0x3d, 0xd8, 0x12, 0xdd}
	if !bytes.Equal(got, want) {
		t.Fatalf("encodeCredentialBlob = % x, want % x", got, want)
	}
}

func TestCredentialBlobRoundTripsNonBMPCharacters(t *testing.T) {
	for _, value := range []string{"", "hunter2", "päss", "🔒", "𐐷 mixed 😀 text", "\x00inside"} {
		decoded, ok := decodeCredentialBlob(encodeCredentialBlob(value))
		if value == "" {
			if ok {
				t.Errorf("empty blob must report not found")
			}
			continue
		}
		if !ok || decoded != value {
			t.Errorf("round trip of %q = %q (ok=%v)", value, decoded, ok)
		}
	}
}

func TestDecodeCredentialBlobRejectsMalformedInput(t *testing.T) {
	if _, ok := decodeCredentialBlob(nil); ok {
		t.Error("nil blob must be rejected")
	}
	if _, ok := decodeCredentialBlob([]byte{0x3d, 0xd8, 0x12}); ok {
		t.Error("odd-length blob must be rejected")
	}
}
