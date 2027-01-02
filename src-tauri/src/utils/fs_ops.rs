//! Filesystem helpers that keep downloads and backups from damaging existing data.

use std::fs::{self, File, OpenOptions};
use std::io::{self, Write as _};
use std::path::{Path, PathBuf};

use serde::Serialize;

use crate::error::{AppError, Result};
use crate::i18n::current_locale;

/// Build a unique hidden sibling path such as `.name.part-<uuid>`.
pub(crate) fn unique_sibling_path(path: &Path, tag: &str) -> Result<PathBuf> {
    let parent = path
        .parent()
        .ok_or_else(|| AppError::io("Path has no parent directory"))?;
    let file_name = path
        .file_name()
        .and_then(|name| name.to_str())
        .unwrap_or("file");
    Ok(parent.join(format!(".{file_name}.{tag}-{}", uuid::Uuid::new_v4())))
}

/// Create a new unique sibling file, retrying if a UUID collides.
pub(crate) fn create_unique_sibling_file(path: &Path, tag: &str) -> Result<(PathBuf, File)> {
    create_unique_sibling_file_with_options(path, tag, OpenOptions::new())
}

/// Create a unique sibling file with caller-specified creation options.
pub(crate) fn create_unique_sibling_file_with_options(
    path: &Path,
    tag: &str,
    mut options: OpenOptions,
) -> Result<(PathBuf, File)> {
    options.write(true).create_new(true);
    for _ in 0..8 {
        let candidate = unique_sibling_path(path, tag)?;
        match options.open(&candidate) {
            Ok(file) => return Ok((candidate, file)),
            Err(error) if error.kind() == io::ErrorKind::AlreadyExists => {}
            Err(error) => {
                return Err(AppError::io(format!(
                    "Failed to create temporary file: {}",
                    error
                )));
            }
        }
    }

    Err(AppError::io(
        "Failed to create a unique temporary file after repeated attempts",
    ))
}

/// Verify that a finished download has the expected byte count.
pub(crate) fn validate_file_length(
    path: &Path,
    expected_total: Option<u64>,
    written: u64,
) -> Result<()> {
    let actual = fs::metadata(path)
        .map_err(|error| {
            AppError::network(current_locale().download_file_info_failed(&error.to_string()))
        })?
        .len();

    if actual != written {
        return Err(AppError::network(
            current_locale().download_incomplete(written, actual),
        ));
    }

    if let Some(expected) = expected_total {
        if expected != actual {
            return Err(AppError::network(
                current_locale().download_size_mismatch(expected, actual),
            ));
        }
    }

    if actual == 0 {
        return Err(AppError::network(current_locale().download_empty()));
    }

    Ok(())
}

fn destination_exists(dest: &Path) -> Result<bool> {
    match fs::symlink_metadata(dest) {
        Ok(_) => Ok(true),
        Err(error) if error.kind() == io::ErrorKind::NotFound => Ok(false),
        Err(error) => Err(AppError::io(format!(
            "Failed to inspect destination path: {}",
            error
        ))),
    }
}

/// Move `temp` over `dest`, preserving the previous file if the swap fails.
///
/// Windows refuses to rename over an existing file, so the old file is first
/// moved to a unique sibling backup. Only the temporary file is removed on
/// failure; the old file is restored or kept at the backup path.
pub(crate) fn replace_file_atomically(temp: &Path, dest: &Path) -> Result<()> {
    if !destination_exists(dest)? {
        return fs::rename(temp, dest).map_err(|error| {
            AppError::io(format!(
                "Failed to move downloaded file into place: {}",
                error
            ))
        });
    }

    let backup_path = unique_sibling_path(dest, "bak")?;
    fs::rename(dest, &backup_path).map_err(|error| {
        AppError::io(format!(
            "Failed to preserve the existing file before replacement: {}",
            error
        ))
    })?;

    match fs::rename(temp, dest) {
        Ok(()) => {
            if let Err(error) = fs::remove_file(&backup_path) {
                log::warn!(
                    "Replaced file but failed to remove its temporary backup: {}",
                    error
                );
            }
            Ok(())
        }
        Err(replace_error) => match fs::rename(&backup_path, dest) {
            Ok(()) => Err(AppError::io(format!(
                "Failed to replace the existing file; the previous file was restored: {}",
                replace_error
            ))),
            Err(rollback_error) => {
                let backup_name = backup_path
                    .file_name()
                    .and_then(|name| name.to_str())
                    .unwrap_or("backup file");
                Err(AppError::io(format!(
                    "Failed to replace the existing file ({}), and restoring the previous file also failed ({}). The previous file is kept as {} in the same directory",
                    replace_error, rollback_error, backup_name
                )))
            }
        },
    }
}

/// How [`write_json_atomic`] moves the temporary file into place.
pub(crate) enum JsonPublish {
    /// One `fs::rename` onto the destination (launcher config records).
    Rename,
    /// The backup-preserving swap from [`replace_file_atomically`].
    Swap,
}

/// Where an atomic JSON write failed; the payload is the source error text.
///
/// Callers keep their own error contract (command errors or warn logs) by
/// matching on the stage.
#[derive(Debug)]
pub(crate) enum JsonWriteError {
    /// Pretty-printing the value failed.
    Serialize(String),
    /// Creating or writing the temporary file failed.
    WriteTemp(String),
    /// Moving the temporary file onto the destination failed.
    Publish(String),
    /// Restricting the temporary file's permissions failed (Unix only).
    #[cfg(unix)]
    RestrictPermissions(String),
}

/// Serialize `value` as pretty JSON into `temp`, then publish it over `path`.
///
/// The caller picks the temporary path and the publish mode and maps failures
/// itself. On Unix the temporary file is created owner-only (0600) before any
/// bytes are written, so records holding plaintext secrets are never readable
/// by other local users; `restrict_unix_permissions` also re-applies that mode
/// to a pre-existing temporary file before publishing. Windows keeps the
/// default per-user ACL. Any failure after the temporary file is created
/// removes it, so no partially written or unpublished file is left behind.
#[cfg_attr(not(unix), allow(unused_variables))]
pub(crate) fn write_json_atomic<T: Serialize>(
    path: &Path,
    value: &T,
    temp: &Path,
    publish: JsonPublish,
    restrict_unix_permissions: bool,
) -> std::result::Result<(), JsonWriteError> {
    let payload = serde_json::to_vec_pretty(value)
        .map_err(|error| JsonWriteError::Serialize(error.to_string()))?;

    if let Err(error) = write_temp_file(temp, &payload) {
        let _ = fs::remove_file(temp);
        return Err(JsonWriteError::WriteTemp(error.to_string()));
    }

    #[cfg(unix)]
    if restrict_unix_permissions {
        if let Err(error) = restrict_record_permissions(temp) {
            let _ = fs::remove_file(temp);
            return Err(JsonWriteError::RestrictPermissions(error.to_string()));
        }
    }

    let result = match publish {
        JsonPublish::Rename => {
            fs::rename(temp, path).map_err(|error| JsonWriteError::Publish(error.to_string()))
        }
        JsonPublish::Swap => replace_file_atomically(temp, path)
            .map_err(|error| JsonWriteError::Publish(error.to_string())),
    };

    if result.is_err() {
        let _ = fs::remove_file(temp);
    }

    result
}

/// Create or truncate `temp` and write `payload` into it.
///
/// On Unix the file is opened with mode 0600 so it is owner-only from the
/// moment it exists, closing the window before a separate chmod.
fn write_temp_file(temp: &Path, payload: &[u8]) -> io::Result<()> {
    let mut options = OpenOptions::new();
    options.write(true).create(true).truncate(true);
    #[cfg(unix)]
    {
        use std::os::unix::fs::OpenOptionsExt as _;

        options.mode(0o600);
    }
    let mut file = options.open(temp)?;
    file.write_all(payload)
}

/// Keep a record readable by its owner only (Unix).
#[cfg(unix)]
fn restrict_record_permissions(path: &Path) -> io::Result<()> {
    use std::os::unix::fs::PermissionsExt as _;

    fs::set_permissions(path, fs::Permissions::from_mode(0o600))
}

/// How [`replace_dir_with_backup`] restores the backup when the swap fails.
pub(crate) enum DirRollback {
    /// Restore the backup without touching a re-created destination (plugins).
    Plain,
    /// Remove a re-created destination before restoring the backup (WebUI dist).
    ClearDestination,
}

/// Failure of a directory swap; carries the raw source errors so each caller
/// keeps its own error contract.
#[derive(Debug)]
pub(crate) enum DirReplaceError {
    /// Moving the existing directory to the backup failed.
    BackupMove(io::Error),
    /// Moving the staged directory into place failed; `rollback` is set when
    /// restoring the backup failed as well.
    Replace {
        error: io::Error,
        rollback: Option<io::Error>,
    },
}

/// Replace `dest` with `temp`, first moving an existing `dest` to `backup`.
///
/// Returns whether a previous directory was backed up; the caller removes
/// `backup` once the swap succeeded. On failure the backup is restored when
/// possible, and the raw errors are reported through [`DirReplaceError`].
pub(crate) fn replace_dir_with_backup(
    temp: &Path,
    dest: &Path,
    backup: &Path,
    rollback: DirRollback,
) -> std::result::Result<bool, DirReplaceError> {
    let had_previous = dest.exists();
    if had_previous {
        fs::rename(dest, backup).map_err(DirReplaceError::BackupMove)?;
    }

    match fs::rename(temp, dest) {
        Ok(()) => Ok(had_previous),
        Err(error) => {
            let rollback_error = if had_previous {
                if matches!(rollback, DirRollback::ClearDestination) {
                    // A failed rename leaves no destination behind, but a
                    // concurrently re-created one must go before the backup
                    // can return.
                    let _ = fs::remove_dir_all(dest);
                }
                fs::rename(backup, dest).err()
            } else {
                None
            };
            Err(DirReplaceError::Replace {
                error,
                rollback: rollback_error,
            })
        }
    }
}

/// Remove a directory if present; a missing directory counts as success.
pub(crate) fn remove_dir_if_exists(path: &Path) -> io::Result<()> {
    match fs::remove_dir_all(path) {
        Ok(()) => Ok(()),
        Err(error) if error.kind() == io::ErrorKind::NotFound => Ok(()),
        Err(error) => Err(error),
    }
}

/// Remove a directory if present, logging real failures under `label`.
///
/// `label` should describe the directory and may include a redacted path.
/// A missing directory is silent because it was already gone.
pub(crate) fn remove_dir_logged(path: &Path, label: &str) {
    if let Err(error) = remove_dir_if_exists(path) {
        log::warn!("Failed to remove {label}: {error}");
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    struct TestDir(PathBuf);

    impl TestDir {
        fn new(label: &str) -> Result<Self> {
            let path = std::env::temp_dir().join(format!(
                "astrbot-launcher-fs-ops-{}-{}",
                label,
                uuid::Uuid::new_v4()
            ));
            fs::create_dir_all(&path)?;
            Ok(Self(path))
        }

        fn path(&self) -> &Path {
            &self.0
        }
    }

    impl Drop for TestDir {
        fn drop(&mut self) {
            let _ = fs::remove_dir_all(&self.0);
        }
    }

    fn write_file(path: &Path, content: &[u8]) -> Result<()> {
        let mut file = File::create(path)?;
        file.write_all(content)?;
        Ok(())
    }

    #[test]
    fn unique_temporary_files_do_not_collide() -> Result<()> {
        let dir = TestDir::new("unique")?;
        let dest = dir.path().join("artifact.zip");

        let (first_path, first_file) = create_unique_sibling_file(&dest, "part")?;
        let (second_path, second_file) = create_unique_sibling_file(&dest, "part")?;

        assert_ne!(first_path, second_path);
        assert!(first_path.exists());
        assert!(second_path.exists());
        drop(first_file);
        drop(second_file);
        Ok(())
    }

    #[test]
    fn length_validation_rejects_mismatch_and_empty_files() -> Result<()> {
        let dir = TestDir::new("length")?;
        let path = dir.path().join("payload.bin");
        write_file(&path, b"abc")?;

        validate_file_length(&path, Some(3), 3)?;
        validate_file_length(&path, None, 3)?;
        assert!(validate_file_length(&path, Some(4), 3).is_err());
        assert!(validate_file_length(&path, None, 4).is_err());

        let empty = dir.path().join("empty.bin");
        write_file(&empty, b"")?;
        assert!(validate_file_length(&empty, None, 0).is_err());
        Ok(())
    }

    #[test]
    fn atomic_replacement_installs_new_content() -> Result<()> {
        let dir = TestDir::new("replace-ok")?;
        let dest = dir.path().join("artifact.bin");
        let temp = dir.path().join(".artifact.part-test");
        write_file(&dest, b"old")?;
        write_file(&temp, b"new")?;

        replace_file_atomically(&temp, &dest)?;

        assert_eq!(fs::read(&dest)?, b"new");
        assert!(!temp.exists());
        assert_eq!(fs::read_dir(dir.path())?.count(), 1);
        Ok(())
    }

    #[test]
    fn atomic_replacement_restores_old_content_on_failure() -> Result<()> {
        let dir = TestDir::new("replace-rollback")?;
        let dest = dir.path().join("artifact.bin");
        let missing_temp = dir.path().join(".artifact.part-missing");
        write_file(&dest, b"old")?;

        assert!(replace_file_atomically(&missing_temp, &dest).is_err());

        assert_eq!(fs::read(&dest)?, b"old");
        assert_eq!(fs::read_dir(dir.path())?.count(), 1);
        Ok(())
    }

    #[test]
    fn json_writes_publish_pretty_records() -> Result<()> {
        let dir = TestDir::new("json-rename")?;
        let dest = dir.path().join("record.json");
        let temp = dest.with_extension("json.tmp");

        write_json_atomic(
            &dest,
            &serde_json::json!({"name": "launcher"}),
            &temp,
            JsonPublish::Rename,
            false,
        )
        .map_err(|error| AppError::io(format!("{error:?}")))?;

        let written = fs::read_to_string(&dest)?;
        assert!(written.contains("\"name\": \"launcher\""));
        assert!(!temp.exists());
        Ok(())
    }

    #[test]
    fn json_writes_swap_over_existing_records() -> Result<()> {
        let dir = TestDir::new("json-swap")?;
        let dest = dir.path().join("cache.json");
        let temp = dir.path().join(".cache.json.tmp-test");
        write_file(&dest, b"{\"old\": true}")?;

        write_json_atomic(
            &dest,
            &serde_json::json!({"fresh": true}),
            &temp,
            JsonPublish::Swap,
            false,
        )
        .map_err(|error| AppError::io(format!("{error:?}")))?;

        let written = fs::read_to_string(&dest)?;
        assert!(written.contains("\"fresh\": true"));
        assert!(!temp.exists());
        // The swap's own backup must be cleaned up behind it.
        assert_eq!(fs::read_dir(dir.path())?.count(), 1);
        Ok(())
    }

    #[cfg(unix)]
    #[test]
    fn restricted_json_writes_are_readable_by_the_owner_only() -> Result<()> {
        use std::os::unix::fs::PermissionsExt as _;

        let dir = TestDir::new("json-restrict")?;
        let dest = dir.path().join("record.json");
        let temp = dest.with_extension("json.tmp");

        write_json_atomic(
            &dest,
            &serde_json::json!({}),
            &temp,
            JsonPublish::Rename,
            true,
        )
        .map_err(|error| AppError::io(format!("{error:?}")))?;

        let mode = fs::metadata(&dest)?.permissions().mode() & 0o777;
        assert_eq!(mode, 0o600);
        Ok(())
    }

    #[cfg(unix)]
    #[test]
    fn json_temp_files_are_owner_only_from_creation() -> Result<()> {
        use std::os::unix::fs::PermissionsExt as _;

        let dir = TestDir::new("json-temp-mode")?;
        let dest = dir.path().join("cache.json");
        let temp = dest.with_extension("json.tmp");

        write_json_atomic(
            &dest,
            &serde_json::json!({"token": "secret"}),
            &temp,
            JsonPublish::Rename,
            false,
        )
        .map_err(|error| AppError::io(format!("{error:?}")))?;

        let mode = fs::metadata(&dest)?.permissions().mode() & 0o777;
        assert_eq!(mode, 0o600);
        Ok(())
    }

    #[test]
    fn json_publish_failure_removes_the_temporary_file() -> Result<()> {
        let dir = TestDir::new("json-publish-fail")?;
        let dest = dir.path().join("record.json");
        let temp = dest.with_extension("json.tmp");
        fs::create_dir_all(&dest)?;

        let result = write_json_atomic(
            &dest,
            &serde_json::json!({"secret": "token"}),
            &temp,
            JsonPublish::Rename,
            false,
        );

        assert!(matches!(result, Err(JsonWriteError::Publish(_))));
        assert!(!temp.exists());
        assert_eq!(fs::read_dir(dir.path())?.count(), 1);
        Ok(())
    }

    #[test]
    fn directory_replacement_installs_the_staged_tree() -> Result<()> {
        let dir = TestDir::new("dir-replace-ok")?;
        let dest = dir.path().join("dist");
        let temp = dir.path().join(".dist-staging-test");
        let backup = dir.path().join(".dist-backup-test");
        fs::create_dir_all(&dest)?;
        write_file(&dest.join("old.txt"), b"old")?;
        fs::create_dir_all(&temp)?;
        write_file(&temp.join("new.txt"), b"new")?;

        let had_previous = replace_dir_with_backup(&temp, &dest, &backup, DirRollback::Plain)
            .map_err(|error| AppError::io(format!("{error:?}")))?;

        assert!(had_previous);
        assert_eq!(fs::read(dest.join("new.txt"))?, b"new");
        assert!(!temp.exists());
        assert_eq!(fs::read(backup.join("old.txt"))?, b"old");

        remove_dir_if_exists(&backup)?;
        assert!(!backup.exists());
        Ok(())
    }

    #[test]
    fn directory_replacement_restores_the_previous_tree_on_failure() -> Result<()> {
        let dir = TestDir::new("dir-replace-rollback")?;
        let dest = dir.path().join("dist");
        let missing_temp = dir.path().join(".dist-staging-missing");
        let backup = dir.path().join(".dist-backup-test");
        fs::create_dir_all(&dest)?;
        write_file(&dest.join("old.txt"), b"old")?;

        assert!(matches!(
            replace_dir_with_backup(&missing_temp, &dest, &backup, DirRollback::ClearDestination),
            Err(DirReplaceError::Replace { rollback: None, .. })
        ));

        assert_eq!(fs::read(dest.join("old.txt"))?, b"old");
        assert!(!backup.exists());
        Ok(())
    }

    #[test]
    fn directory_replacement_reports_a_failed_backup_move() -> Result<()> {
        let dir = TestDir::new("dir-backup-fail")?;
        let dest = dir.path().join("dist");
        let backup = dir.path().join("missing-parent").join(".dist-backup-test");
        fs::create_dir_all(&dest)?;

        assert!(matches!(
            replace_dir_with_backup(
                &dir.path().join(".dist-staging-test"),
                &dest,
                &backup,
                DirRollback::Plain
            ),
            Err(DirReplaceError::BackupMove(_))
        ));

        assert!(dest.is_dir());
        Ok(())
    }
}
