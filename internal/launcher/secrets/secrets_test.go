package secrets

import "testing"

// mockBackend is an in-memory credential store with injectable failures,
// so package behaviour is verified without touching the OS store.
type mockBackend struct {
	entries     map[string]string
	failAll     bool
	failGet     bool
	ignoreSet   bool
	overrideGet *string
}

func (m *mockBackend) Get(key string) (string, bool, error) {
	if m.failAll || m.failGet {
		return "", false, errMockUnavailable
	}
	if m.overrideGet != nil {
		return *m.overrideGet, true, nil
	}
	value, found := m.entries[key]
	return value, found, nil
}

func (m *mockBackend) Set(key, value string) error {
	if m.failAll {
		return errMockUnavailable
	}
	if m.ignoreSet {
		return nil
	}
	if m.entries == nil {
		m.entries = map[string]string{}
	}
	m.entries[key] = value
	return nil
}

func (m *mockBackend) Delete(key string) error {
	if m.failAll {
		return errMockUnavailable
	}
	delete(m.entries, key)
	return nil
}

type mockError string

func (e mockError) Error() string { return string(e) }

const errMockUnavailable = mockError("simulated keychain failure")

func useMock(backend Backend) func() {
	previous := current()
	RegisterBackend(backend)
	return func() { RegisterBackend(previous) }
}

func TestStoreAndResolveRoundTrip(t *testing.T) {
	restore := useMock(&mockBackend{entries: map[string]string{}})
	defer restore()

	if !StoreSecret(ProxyPasswordKey, "hunter2") {
		t.Fatal("StoreSecret reported the mock backend as unusable")
	}
	if got := GetSecret(ProxyPasswordKey); got != "hunter2" {
		t.Errorf("GetSecret = %q, want %q", got, "hunter2")
	}
	if !HasSecret(ProxyPasswordKey, "") {
		t.Error("HasSecret should see the stored value")
	}
	DeleteSecret(ProxyPasswordKey)
	if got := GetSecret(ProxyPasswordKey); got != "" {
		t.Errorf("GetSecret after delete = %q, want empty", got)
	}
}

func TestUnavailableStoreDegradesToPlaintext(t *testing.T) {
	restore := useMock(&mockBackend{failAll: true})
	defer restore()

	if StoreSecret(ProxyPasswordKey, "hunter2") {
		t.Error("StoreSecret must report failure when the store is unusable")
	}
	if got := GetSecret(ProxyPasswordKey); got != "" {
		t.Errorf("GetSecret = %q, want empty when the store is unusable", got)
	}
	// Deleting through a broken store must not panic; the failure is
	// logged once and otherwise ignored.
	DeleteSecret(ProxyPasswordKey)
}

func TestResolvePrefersPlaintext(t *testing.T) {
	restore := useMock(&mockBackend{entries: map[string]string{ProxyPasswordKey: "stored"}})
	defer restore()

	if got := ResolveSecret(ProxyPasswordKey, "legacy"); got != "legacy" {
		t.Errorf("ResolveSecret = %q, want the legacy plaintext", got)
	}
	if got := ResolveSecret(ProxyPasswordKey, ""); got != "stored" {
		t.Errorf("ResolveSecret = %q, want the stored secret", got)
	}
	if HasSecret("missing", "") {
		t.Error("HasSecret must be false without any value")
	}
}

func TestInstanceDashboardPasswordKey(t *testing.T) {
	if got, want := InstanceDashboardPasswordKey("abc123"), "instance/abc123/dashboard_password"; got != want {
		t.Errorf("InstanceDashboardPasswordKey = %q, want %q", got, want)
	}
}

func TestStoreSecretRequiresReadBackEquality(t *testing.T) {
	restore := useMock(&mockBackend{entries: map[string]string{}, ignoreSet: true})
	defer restore()

	if StoreSecret(ProxyPasswordKey, "hunter2") {
		t.Fatal("StoreSecret must fail when the credential store drops the write")
	}
}

func TestStoreSecretRejectsMismatchedReadBack(t *testing.T) {
	mismatch := "something-else"
	restore := useMock(&mockBackend{entries: map[string]string{}, overrideGet: &mismatch})
	defer restore()

	if StoreSecret(ProxyPasswordKey, "hunter2") {
		t.Fatal("StoreSecret must fail when read-back differs from the stored value")
	}
}

func TestStoreSecretFailsWhenReadBackErrors(t *testing.T) {
	restore := useMock(&mockBackend{entries: map[string]string{}, failGet: true})
	defer restore()

	if StoreSecret(ProxyPasswordKey, "hunter2") {
		t.Fatal("StoreSecret must fail when the read-back itself fails")
	}
}

func TestStoreSecretRoundTripsNonBMPValue(t *testing.T) {
	restore := useMock(&mockBackend{entries: map[string]string{}})
	defer restore()

	const value = "päss🔒𐐷"
	if !StoreSecret(ProxyPasswordKey, value) {
		t.Fatal("StoreSecret rejected a round-tripping non-BMP value")
	}
	if got := GetSecret(ProxyPasswordKey); got != value {
		t.Errorf("GetSecret = %q, want %q", got, value)
	}
}
