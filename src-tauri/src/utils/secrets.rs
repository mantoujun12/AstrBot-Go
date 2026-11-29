//! OS keychain storage for launcher secrets (dashboard and proxy passwords).
//!
//! Secrets live in the platform credential store (Windows Credential Manager,
//! macOS Keychain, or the Linux Secret Service) under [`SERVICE_NAME`]. The
//! JSON config records only carry plaintext for legacy values that have not
//! been migrated yet, or as a fallback while no keychain is usable.
//!
//! Every operation is best-effort: a missing or broken keychain must never
//! break sign-in or settings saves, so failures degrade to the plaintext
//! behavior instead of erroring out. Secret values are never logged.

use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::Arc;

#[cfg(not(test))]
use std::sync::{LazyLock, RwLock};

/// Keychain service name; matches the Tauri bundle identifier.
const SERVICE_NAME: &str = "com.github.mantoujun12.astrbot-go";

/// Keychain entry key for the HTTP proxy password in `config.json`.
pub(crate) const PROXY_PASSWORD_KEY: &str = "proxy_password";

/// Keychain entry key for one instance's dashboard password in `manifest.json`.
pub(crate) fn instance_dashboard_password_key(instance_id: &str) -> String {
    format!("instance/{instance_id}/dashboard_password")
}

/// Credential-store backend. Errors are plain diagnostic strings: they are
/// only ever logged, never shown to the user, and never contain secrets.
pub(crate) trait SecretStore: Send + Sync {
    /// `Ok(None)` means the entry does not exist; `Err` means the backend
    /// itself failed (unavailable, locked, permission denied, ...).
    fn get(&self, key: &str) -> std::result::Result<Option<String>, String>;
    fn set(&self, key: &str, value: &str) -> std::result::Result<(), String>;
    /// Deleting a missing entry is not an error.
    fn delete(&self, key: &str) -> std::result::Result<(), String>;
}

/// Production backend: the platform credential store via the `keyring` crate.
#[cfg(not(test))]
struct OsKeychainStore;

#[cfg(not(test))]
impl SecretStore for OsKeychainStore {
    fn get(&self, key: &str) -> std::result::Result<Option<String>, String> {
        let entry = keyring::Entry::new(SERVICE_NAME, key).map_err(|error| error.to_string())?;
        match entry.get_password() {
            Ok(password) => Ok(Some(password)),
            Err(keyring::Error::NoEntry) => Ok(None),
            Err(error) => Err(error.to_string()),
        }
    }

    fn set(&self, key: &str, value: &str) -> std::result::Result<(), String> {
        keyring::Entry::new(SERVICE_NAME, key)
            .and_then(|entry| entry.set_password(value))
            .map_err(|error| error.to_string())
    }

    fn delete(&self, key: &str) -> std::result::Result<(), String> {
        let entry = keyring::Entry::new(SERVICE_NAME, key).map_err(|error| error.to_string())?;
        match entry.delete_credential() {
            Ok(()) | Err(keyring::Error::NoEntry) => Ok(()),
            Err(error) => Err(error.to_string()),
        }
    }
}

#[cfg(not(test))]
static STORE: LazyLock<RwLock<Arc<dyn SecretStore>>> =
    LazyLock::new(|| RwLock::new(Arc::new(OsKeychainStore)));

#[cfg(not(test))]
fn store() -> Arc<dyn SecretStore> {
    crate::utils::sync::read_lock_recover(&STORE, "SECRET_STORE").clone()
}

/// Test builds never construct the OS backend: the store is a keyring
/// mock-backed store installed per test thread (see `test_support`).
#[cfg(test)]
fn store() -> Arc<dyn SecretStore> {
    test_support::current_store()
}

/// Set once the keychain has failed in this process, so the warning about the
/// plaintext fallback is logged once instead of on every operation.
static UNAVAILABLE_WARNED: AtomicBool = AtomicBool::new(false);

fn warn_unavailable_once(error: &str) {
    if !UNAVAILABLE_WARNED.swap(true, Ordering::Relaxed) {
        log::warn!(
            "OS keychain is unavailable ({error}); secrets fall back to plaintext config storage"
        );
    }
}

/// Write a secret to the keychain. Returns `false` when the keychain is
/// unusable, in which case the caller must keep the plaintext fallback.
pub(crate) fn store_secret(key: &str, value: &str) -> bool {
    match store().set(key, value) {
        Ok(()) => true,
        Err(error) => {
            warn_unavailable_once(&error);
            false
        }
    }
}

/// Read a secret from the keychain. `None` means the entry is missing or the
/// keychain is unusable; callers then use the plaintext fallback field.
pub(crate) fn get_secret(key: &str) -> Option<String> {
    match store().get(key) {
        Ok(value) => value,
        Err(error) => {
            warn_unavailable_once(&error);
            None
        }
    }
}

/// Delete a secret from the keychain. Best-effort: failures are logged once
/// and otherwise ignored, so clearing a password or deleting an instance
/// never fails because of the keychain.
pub(crate) fn delete_secret(key: &str) {
    if let Err(error) = store().delete(key) {
        warn_unavailable_once(&error);
    }
}

/// Resolve the effective secret value. A non-empty plaintext field (legacy
/// data or the no-keychain fallback) always wins; otherwise the keychain is
/// the source of truth.
pub(crate) fn resolve_secret(key: &str, plaintext: &str) -> String {
    if !plaintext.is_empty() {
        return plaintext.to_string();
    }
    get_secret(key).unwrap_or_default()
}

/// Whether a usable secret exists, either as plaintext or in the keychain.
pub(crate) fn has_secret(key: &str, plaintext: &str) -> bool {
    !plaintext.is_empty() || get_secret(key).is_some()
}

#[cfg(test)]
pub(crate) mod test_support {
    use super::SecretStore;
    use std::cell::RefCell;
    use std::collections::HashMap;
    use std::sync::{Arc, LazyLock, Mutex, Once};

    /// Failure injection for tests that simulate an unusable keychain.
    #[derive(Debug, Clone, Copy, PartialEq, Eq)]
    pub(crate) enum FailMode {
        /// Every operation fails, like a missing secret-service daemon.
        All,
        /// Reads fail but writes succeed, so migration read-back verification
        /// fails after a successful store.
        Reads,
    }

    /// In-memory store backed by keyring's mock credential store, so tests
    /// exercise the real `keyring::Entry` API without touching the OS
    /// keychain. Entries are cached because the mock credential only keeps
    /// its secret inside the entry instance.
    pub(crate) struct MockStore {
        entries: Mutex<HashMap<String, Arc<keyring::Entry>>>,
        fail_mode: Mutex<Option<FailMode>>,
    }

    impl MockStore {
        fn new() -> Self {
            ensure_mock_builder();
            Self {
                entries: Mutex::new(HashMap::new()),
                fail_mode: Mutex::new(None),
            }
        }

        pub(crate) fn set_fail_mode(&self, mode: Option<FailMode>) {
            *self.fail_mode.lock().unwrap_or_else(|p| p.into_inner()) = mode;
        }

        fn entry_for(&self, key: &str) -> std::result::Result<Arc<keyring::Entry>, String> {
            let mut entries = self.entries.lock().unwrap_or_else(|p| p.into_inner());
            if let Some(entry) = entries.get(key) {
                return Ok(Arc::clone(entry));
            }
            let entry = Arc::new(
                keyring::Entry::new(super::SERVICE_NAME, key).map_err(|error| error.to_string())?,
            );
            entries.insert(key.to_string(), Arc::clone(&entry));
            drop(entries);
            Ok(entry)
        }

        fn failure(&self, read: bool) -> Option<String> {
            let mode = *self.fail_mode.lock().unwrap_or_else(|p| p.into_inner());
            match mode {
                Some(FailMode::All) => Some("simulated keychain failure".to_string()),
                Some(FailMode::Reads) if read => {
                    Some("simulated keychain read failure".to_string())
                }
                _ => None,
            }
        }
    }

    impl SecretStore for MockStore {
        fn get(&self, key: &str) -> std::result::Result<Option<String>, String> {
            if let Some(error) = self.failure(true) {
                return Err(error);
            }
            match self.entry_for(key)?.get_password() {
                Ok(password) => Ok(Some(password)),
                Err(keyring::Error::NoEntry) => Ok(None),
                Err(error) => Err(error.to_string()),
            }
        }

        fn set(&self, key: &str, value: &str) -> std::result::Result<(), String> {
            if let Some(error) = self.failure(false) {
                return Err(error);
            }
            self.entry_for(key)?
                .set_password(value)
                .map_err(|error| error.to_string())
        }

        fn delete(&self, key: &str) -> std::result::Result<(), String> {
            if let Some(error) = self.failure(false) {
                return Err(error);
            }
            match self.entry_for(key)?.delete_credential() {
                Ok(()) | Err(keyring::Error::NoEntry) => Ok(()),
                Err(error) => Err(error.to_string()),
            }
        }
    }

    fn ensure_mock_builder() {
        static ONCE: Once = Once::new();
        ONCE.call_once(|| {
            keyring::set_default_credential_builder(keyring::mock::default_credential_builder());
        });
    }

    thread_local! {
        static CURRENT: RefCell<Option<Arc<MockStore>>> = const { RefCell::new(None) };
    }

    /// Install a fresh mock store for the current test thread. Parallel tests
    /// each get their own store, so neither secrets nor failure injection can
    /// leak between them.
    pub(crate) fn use_mock_store() -> Arc<MockStore> {
        let store = Arc::new(MockStore::new());
        CURRENT.with(|current| *current.borrow_mut() = Some(Arc::clone(&store)));
        store
    }

    /// The store used by tests that did not install their own: a shared mock,
    /// so even an unexpected call can never reach the real OS keychain.
    pub(crate) fn current_store() -> Arc<dyn SecretStore> {
        if let Some(store) = CURRENT.with(|current| current.borrow().clone()) {
            return store;
        }
        static SHARED: LazyLock<Arc<MockStore>> = LazyLock::new(|| Arc::new(MockStore::new()));
        let store: Arc<MockStore> = Arc::clone(&SHARED);
        store
    }
}

#[cfg(test)]
mod tests {
    use super::test_support::{use_mock_store, FailMode};
    use super::*;

    fn unique_key(label: &str) -> String {
        format!("test/{label}/{}", uuid::Uuid::new_v4())
    }

    #[test]
    fn stored_secrets_round_trip_through_the_keychain() {
        use_mock_store();
        let key = unique_key("round-trip");
        assert!(store_secret(&key, "s3cret"));
        assert_eq!(get_secret(&key).as_deref(), Some("s3cret"));

        assert!(store_secret(&key, "n3w"));
        assert_eq!(get_secret(&key).as_deref(), Some("n3w"));
    }

    #[test]
    fn delete_removes_the_entry() {
        use_mock_store();
        let key = unique_key("delete");
        assert!(store_secret(&key, "gone"));
        delete_secret(&key);
        assert_eq!(get_secret(&key), None);

        // Deleting a missing entry is not an error.
        delete_secret(&key);
    }

    #[test]
    fn plaintext_wins_over_the_keychain_for_legacy_values() {
        use_mock_store();
        let key = unique_key("resolve");
        assert!(store_secret(&key, "from-keychain"));

        assert_eq!(resolve_secret(&key, "from-json"), "from-json");
        assert_eq!(resolve_secret(&key, ""), "from-keychain");
        assert_eq!(resolve_secret(&unique_key("missing"), ""), "");
    }

    #[test]
    fn has_secret_covers_plaintext_and_keychain() {
        use_mock_store();
        let key = unique_key("has");
        assert!(!has_secret(&key, ""));
        assert!(has_secret(&key, "plaintext"));

        assert!(store_secret(&key, "stored"));
        assert!(has_secret(&key, ""));
    }

    #[test]
    fn an_unavailable_keychain_fails_closed() {
        let store = use_mock_store();
        store.set_fail_mode(Some(FailMode::All));

        let key = unique_key("down");
        assert!(!store_secret(&key, "lost"));
        assert_eq!(get_secret(&key), None);
        // Best-effort delete must not panic without a keychain.
        delete_secret(&key);
        assert!(!has_secret(&key, ""));
        assert_eq!(resolve_secret(&key, "json-kept"), "json-kept");
    }
}
