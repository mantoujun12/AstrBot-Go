//go:build windows

package notify

import "testing"

func TestFocusProtocolCommandQuotesExecutable(t *testing.T) {
	got := focusProtocolCommand(`C:\Program Files\AstrBot & Co\astrbot-go.exe`)
	want := `"C:\Program Files\AstrBot & Co\astrbot-go.exe" "%1"`
	if got != want {
		t.Fatalf("focusProtocolCommand = %q, want %q", got, want)
	}
}
