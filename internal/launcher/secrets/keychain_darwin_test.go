//go:build darwin && !ios

package secrets

import (
	"strings"
	"testing"
)

func TestDecodeKeychainValueStoresRawUTF8(t *testing.T) {
	for _, value := range []string{"", "hunter2", "päss", "🔒", "𐐷 mixed 😀 text", "\x00inside"} {
		decoded, err := decodeKeychainValue([]byte(value))
		if err != nil || decoded != value {
			t.Errorf("decodeKeychainValue(%q) = (%q, %v)", value, decoded, err)
		}
	}
	if _, err := decodeKeychainValue([]byte{0xff, 0xfe}); err == nil {
		t.Error("invalid UTF-8 must be rejected")
	}
}

func TestKeychainAccountRejectsEmptyAndNUL(t *testing.T) {
	if _, err := keychainAccount(""); err == nil {
		t.Error("empty account must be rejected")
	}
	if _, err := keychainAccount("a\x00b"); err == nil {
		t.Error("account containing NUL must be rejected")
	}
	account, err := keychainAccount(InstanceDashboardPasswordKey("abc123"))
	if err != nil || string(account) != "instance/abc123/dashboard_password" {
		t.Fatalf("keychainAccount = (%q, %v)", account, err)
	}
}

func TestKeychainStatusErrorsAreReadable(t *testing.T) {
	cases := map[int32]string{
		-25291: "not available",
		-25293: "authentication failed",
		-25308: "interaction is not allowed",
		-25300: "item not found",
	}
	for status, want := range cases {
		err := keychainStatusError("SecKeychainFindGenericPassword", status)
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "SecKeychainFindGenericPassword") {
			t.Errorf("status %d error = %v, want description containing %q and operation", status, err, want)
		}
	}
}
