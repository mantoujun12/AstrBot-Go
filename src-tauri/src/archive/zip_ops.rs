use std::fs;
use std::io::Read as _;
use std::path::{Path, PathBuf};

use crate::error::{AppError, Result};
use crate::utils::archive_path::parse_entry_rel_path;

use super::extract::write_entry;
use super::links::{create_queued_symlinks, queue_symlink, QueuedSymlink};
use super::path::{detect_common_top_dir, resolve_within_dir, strip_common_top_dir};

pub(crate) struct ZipExpansionLimits {
    pub(crate) entry_bytes: u64,
    pub(crate) total_bytes: u64,
}

/// Extract zip entries using a caller-provided destination resolver.
///
/// Returning `None` from `destination_for` skips the entry.
pub(crate) fn extract_zip_mapped<F>(
    archive_path: &Path,
    dest_dir: &Path,
    destination_for: F,
) -> Result<()>
where
    F: FnMut(&str) -> Option<PathBuf>,
{
    extract_zip_mapped_inner(archive_path, dest_dir, None, destination_for)
}

pub(crate) fn extract_zip_mapped_limited<F>(
    archive_path: &Path,
    dest_dir: &Path,
    limits: ZipExpansionLimits,
    destination_for: F,
) -> Result<()>
where
    F: FnMut(&str) -> Option<PathBuf>,
{
    extract_zip_mapped_inner(archive_path, dest_dir, Some(limits), destination_for)
}

fn extract_zip_mapped_inner<F>(
    archive_path: &Path,
    dest_dir: &Path,
    limits: Option<ZipExpansionLimits>,
    mut destination_for: F,
) -> Result<()>
where
    F: FnMut(&str) -> Option<PathBuf>,
{
    let file = fs::File::open(archive_path).map_err(|e| AppError::io(e.to_string()))?;
    let mut archive = zip::ZipArchive::new(file).map_err(|e| AppError::io(e.to_string()))?;
    if let Some(limits) = &limits {
        let mut remaining = limits.total_bytes;
        for index in 0..archive.len() {
            let size = archive
                .by_index_data(index)
                .map_err(|e| AppError::io(e.to_string()))?
                .size();
            if size > limits.entry_bytes {
                return Err(AppError::io(format!(
                    "ZIP entry exceeds the expanded size limit of {} bytes",
                    limits.entry_bytes
                )));
            }
            remaining = remaining.checked_sub(size).ok_or_else(|| {
                AppError::io(format!(
                    "ZIP archive exceeds the total expanded size limit of {} bytes",
                    limits.total_bytes
                ))
            })?;
        }
    }
    fs::create_dir_all(dest_dir).map_err(|e| AppError::io(e.to_string()))?;
    let mut pending_symlinks: Vec<QueuedSymlink> = Vec::new();

    for index in 0..archive.len() {
        let mut entry = archive
            .by_index(index)
            .map_err(|e| AppError::io(e.to_string()))?;

        let raw_name = entry
            .name()
            .map_err(|e| AppError::io(e.to_string()))?
            .to_string();

        if parse_entry_rel_path(&raw_name).is_none() {
            return Err(AppError::io(format!(
                "archive contains unsafe zip path: {raw_name:?}"
            )));
        }

        let Some(out_path) = destination_for(&raw_name) else {
            continue;
        };
        let resolved_out_path = resolve_within_dir(dest_dir, &out_path)?;

        let is_symlink = entry.is_symlink();
        let is_dir = entry.is_dir();
        let unix_mode = entry.unix_mode();
        let size = entry.size();
        // Capping each reader at its preflighted size also bounds the sum of
        // bytes emitted, even if the archive metadata understates the output.
        let mut reader = entry
            .by_ref()
            .take(if limits.is_some() { size } else { u64::MAX });
        if is_symlink {
            let mut target = String::new();
            reader
                .read_to_string(&mut target)
                .map_err(|e| AppError::io(e.to_string()))?;
            if limits.is_some() && target.len() as u64 != size {
                return Err(AppError::io(
                    "ZIP symlink target size does not match its declaration",
                ));
            }
            let pending = queue_symlink(&resolved_out_path, Path::new(&target), dest_dir)?;
            pending_symlinks.push(pending);
        } else {
            write_entry(
                &resolved_out_path,
                is_dir,
                &mut reader,
                unix_mode,
                (!is_dir).then_some(size),
            )?;
        }
        // Take stops at the budget without reaching the decoder's EOF.
        // Check for excess output and let the decoder validate EOF/CRC.
        if limits.is_some()
            && (is_symlink || !is_dir)
            && entry
                .read(&mut [0])
                .map_err(|e| AppError::io(e.to_string()))?
                != 0
        {
            return Err(AppError::io("ZIP entry expands beyond its declared size"));
        }
    }

    create_queued_symlinks(pending_symlinks)?;

    Ok(())
}

/// Verify that a zip archive is structurally readable and not truncated.
///
/// Opening the archive parses its central directory; visiting every entry also
/// forces each local header to be read and bounds-checks the compressed data.
pub(crate) fn validate_zip_archive(archive_path: &Path) -> Result<()> {
    let file = fs::File::open(archive_path)
        .map_err(|e| AppError::io(format!("Failed to open zip: {e}")))?;
    let file_len = file
        .metadata()
        .map_err(|e| AppError::io(format!("Failed to read zip metadata: {e}")))?
        .len();
    let mut archive = zip::ZipArchive::new(file)
        .map_err(|e| AppError::io(format!("Zip archive is unreadable or truncated: {e}")))?;

    for index in 0..archive.len() {
        let entry = archive
            .by_index(index)
            .map_err(|e| AppError::io(format!("Zip entry {index} is unreadable: {e}")))?;
        if let Some(data_start) = entry.data_start() {
            let data_end = data_start.saturating_add(entry.compressed_size());
            if data_end > file_len {
                return Err(AppError::io(format!(
                    "Zip entry {index} extends beyond the end of the archive"
                )));
            }
        }
    }

    Ok(())
}

/// Extract zip archive to dest_dir, stripping the top-level directory from the archive.
pub(crate) fn extract_zip_flat(archive_path: &Path, dest_dir: &Path) -> Result<()> {
    let top_dir = {
        let file = fs::File::open(archive_path).map_err(|e| AppError::io(e.to_string()))?;
        let archive = zip::ZipArchive::new(file).map_err(|e| AppError::io(e.to_string()))?;
        let names = archive
            .file_names()
            .map(|name| {
                name.map(|name| name.into_owned())
                    .map_err(|e| AppError::io(e.to_string()))
            })
            .collect::<Result<Vec<String>>>()?;
        detect_common_top_dir(names.iter().map(String::as_str))
    };

    extract_zip_mapped(archive_path, dest_dir, |raw_path| {
        let relative = parse_entry_rel_path(raw_path)?;
        let stripped = strip_common_top_dir(&relative, top_dir.as_deref())?;
        Some(dest_dir.join(stripped))
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::fs::{self, OpenOptions};
    use std::io::Write as _;

    struct TestDir(PathBuf);

    impl TestDir {
        fn new(label: &str) -> Result<Self> {
            let path = std::env::temp_dir().join(format!(
                "astrbot-launcher-zip-{}-{}",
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

    fn write_zip(path: &Path, entries: &[(&str, &[u8])]) -> Result<()> {
        let file = fs::File::create(path)?;
        let mut writer = zip::ZipWriter::new(file);
        let options = zip::write::SimpleFileOptions::default();
        for (name, data) in entries {
            writer.start_file(*name, options)?;
            writer.write_all(data)?;
        }
        let file = writer.finish()?;
        file.sync_all()?;
        Ok(())
    }

    #[test]
    fn zip_validation_accepts_readable_archive() -> Result<()> {
        let dir = TestDir::new("valid")?;
        let zip_path = dir.path().join("valid.zip");
        write_zip(
            &zip_path,
            &[("data/config.json", b"{}"), ("data/nested/a.txt", b"a")],
        )?;

        validate_zip_archive(&zip_path)?;
        Ok(())
    }

    #[test]
    fn zip_validation_rejects_truncated_archive() -> Result<()> {
        let dir = TestDir::new("truncated")?;
        let zip_path = dir.path().join("truncated.zip");
        write_zip(&zip_path, &[("data/config.json", b"{}")])?;

        let len = fs::metadata(&zip_path)?.len();
        OpenOptions::new()
            .write(true)
            .open(&zip_path)?
            .set_len(len - 8)?;

        assert!(validate_zip_archive(&zip_path).is_err());
        Ok(())
    }

    #[test]
    fn bounded_extraction_checks_entry_and_total_sizes_before_writing() -> Result<()> {
        let dir = TestDir::new("size-limits")?;
        let zip_path = dir.path().join("skill.zip");
        write_zip(&zip_path, &[("SKILL.md", b"1234"), ("ref.txt", b"5678")])?;
        let dest = dir.path().join("dest");
        let extract = |entry_bytes, total_bytes| {
            extract_zip_mapped_limited(
                &zip_path,
                &dest,
                ZipExpansionLimits {
                    entry_bytes,
                    total_bytes,
                },
                |name| Some(dest.join(name)),
            )
        };

        assert!(extract(3, 8).is_err());
        assert!(extract(4, 7).is_err());
        assert!(!dest.exists());

        extract(4, 8)?;
        assert_eq!(fs::read(dest.join("SKILL.md"))?, b"1234");
        assert_eq!(fs::read(dest.join("ref.txt"))?, b"5678");
        Ok(())
    }

    #[test]
    fn extraction_rejects_parent_traversal_entry() -> Result<()> {
        let dir = TestDir::new("escape")?;
        let zip_path = dir.path().join("evil.zip");
        write_zip(
            &zip_path,
            &[("data/ok.txt", b"ok"), ("../escape.txt", b"escaped")],
        )?;
        let dest = dir.path().join("dest");
        fs::create_dir_all(&dest)?;

        let result = extract_zip_mapped(&zip_path, &dest, |raw_path| {
            parse_entry_rel_path(raw_path).map(|relative| dest.join(relative))
        });

        assert!(result.is_err());
        assert!(!dir.path().join("escape.txt").exists());
        Ok(())
    }
}
