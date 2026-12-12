use std::cell::Cell;
use std::collections::HashSet;
use std::fs;
use std::io::{self, Read};
use std::path::{Path, PathBuf};

use crate::error::{AppError, Result};
use crate::utils::archive_path::parse_entry_rel_path;

use super::extract::{read_bounded, write_entry, OutputBudget};
use super::links::{create_hard_link_entry, create_queued_symlinks, queue_symlink, QueuedSymlink};
use super::path::{
    finalize_common_top_dir, join_relative_link_target, resolve_within_dir, scan_common_top_dir,
    strip_common_top_dir, validate_rel_link_target,
};
use super::{ExtractionLimits, SymlinkPolicy};

// Each iterator step may buffer GNU long names/links and local PAX records.
const MAX_ENTRY_METADATA_BYTES: u64 = 256 << 10;
const MAX_TAR_METADATA_BYTES: u64 = 64 << 20;

pub(crate) struct TarReader<'a> {
    decoder: flate2::read::GzDecoder<fs::File>,
    remaining: u64,
    metadata_step: &'a Cell<Option<u64>>,
}

impl Read for TarReader<'_> {
    fn read(&mut self, buf: &mut [u8]) -> io::Result<usize> {
        if let Some(remaining) = self.metadata_step.get() {
            if remaining == 0 && !buf.is_empty() {
                return Err(io::Error::other("tar metadata limit exceeded"));
            }
            let len = remaining.min(buf.len() as u64) as usize;
            let read = read_bounded(&mut self.decoder, &mut buf[..len], &mut self.remaining)?;
            self.metadata_step.set(Some(remaining - read as u64));
            Ok(read)
        } else {
            read_bounded(&mut self.decoder, buf, &mut self.remaining)
        }
    }
}

/// Visit parsed entries with a tight reader limit during iterator advancement.
/// Drain payloads outside that phase, including skipped entries, so the next
/// step only reads padding, headers and extension records.
pub(crate) fn visit_tar_gz<T>(
    archive_path: &Path,
    limits: ExtractionLimits,
    mut visit: impl FnMut(&mut tar::Entry<'_, TarReader<'_>>) -> Result<Option<T>>,
) -> Result<Option<T>> {
    let metadata_step = Cell::new(None);
    let mut archive = tar::Archive::new(TarReader {
        decoder: flate2::read::GzDecoder::new(fs::File::open(archive_path)?),
        remaining: limits.total_bytes,
        metadata_step: &metadata_step,
    });
    let mut remaining_metadata = MAX_TAR_METADATA_BYTES;
    let mut payload_budget = OutputBudget::new(limits);
    let mut entries = archive.entries()?;
    loop {
        let allowance = remaining_metadata.min(MAX_ENTRY_METADATA_BYTES);
        metadata_step.set(Some(allowance));
        let entry = entries.next().transpose()?;
        remaining_metadata -= allowance - metadata_step.replace(None).unwrap_or(0);
        let Some(mut entry) = entry else {
            break;
        };

        // The logical size can exceed the bytes read from the decoder for
        // sparse entries. Use tar's effective size, including PAX overrides.
        payload_budget.reserve(entry.size())?;
        if let Some(value) = visit(&mut entry)? {
            return Ok(Some(value));
        }
        io::copy(&mut entry, &mut io::sink())?;
    }
    // Check the gzip trailer, including for archives with an end-of-tar block.
    io::copy(&mut archive.into_inner(), &mut io::sink())?;
    Ok(None)
}

/// Extract tar.gz entries using a caller-provided destination resolver.
///
/// Returning `None` from `destination_for` skips the entry.
pub(crate) fn extract_tar_gz_mapped<F>(
    archive_path: &Path,
    dest_dir: &Path,
    symlinks: SymlinkPolicy,
    limits: ExtractionLimits,
    mut destination_for: F,
) -> Result<()>
where
    F: FnMut(&str) -> Option<PathBuf>,
{
    fs::create_dir_all(dest_dir).map_err(|e| AppError::io(e.to_string()))?;
    let mut extracted_files = HashSet::new();
    let mut pending_symlinks: Vec<QueuedSymlink> = Vec::new();
    let mut budget = OutputBudget::new(limits);

    visit_tar_gz::<()>(archive_path, limits, |entry| {
        let raw_path = {
            let entry_path = entry
                .path()
                .map_err(|error| AppError::io(error.to_string()))?;
            let s = entry_path.as_ref().to_str().ok_or_else(|| {
                AppError::io(format!(
                    "archive entry path is not valid UTF-8: {:?}",
                    entry_path
                ))
            })?;
            s.to_string()
        };

        if parse_entry_rel_path(&raw_path).is_none() {
            return Err(AppError::io(format!(
                "archive contains unsafe entry path: {raw_path:?}"
            )));
        }

        let Some(out_path) = destination_for(&raw_path) else {
            return Ok(None);
        };
        let resolved_out_path = resolve_within_dir(dest_dir, &out_path)?;

        let entry_type = entry.header().entry_type();
        match entry_type {
            tar::EntryType::Symlink => {
                symlinks.check()?;
                let target = entry
                    .link_name()
                    .map_err(|e| AppError::io(e.to_string()))?
                    .ok_or_else(|| AppError::io("symlink entry missing link target"))?;
                let pending = queue_symlink(&resolved_out_path, target.as_ref())?;
                pending_symlinks.push(pending);
            }
            tar::EntryType::Link => {
                let target = entry
                    .link_name()
                    .map_err(|e| AppError::io(e.to_string()))?
                    .ok_or_else(|| AppError::io("hard link entry missing link target"))?;
                let target_str = target
                    .as_ref()
                    .to_str()
                    .ok_or_else(|| AppError::io("hard link target is not valid UTF-8"))?;
                let target_path = target.as_ref();
                validate_rel_link_target(target_path, "hard link")?;

                let mapped_target = destination_for(target_str)
                    .map(|mapped| resolve_within_dir(dest_dir, &mapped))
                    .transpose()?
                    .filter(|candidate| extracted_files.contains(candidate));
                let resolved_target = if let Some(mapped) = mapped_target {
                    mapped
                } else {
                    let parent = resolved_out_path
                        .parent()
                        .ok_or_else(|| AppError::io("hard link entry has no parent directory"))?;
                    let base = dest_dir.canonicalize()?;
                    let relative = join_relative_link_target(&base, parent, target_path)?;
                    let candidate = resolve_within_dir(&base, &relative)?;
                    if !extracted_files.contains(&candidate) {
                        return Err(AppError::io(
                            "hard link target is unsafe or was not extracted earlier in the archive",
                        ));
                    }
                    candidate
                };

                create_hard_link_entry(&resolved_out_path, &resolved_target, &mut budget)?;

                extracted_files.insert(resolved_out_path);
            }
            _ => {
                if !entry_type.is_dir() && !entry_type.is_file() {
                    return Err(AppError::io(format!(
                        "unsupported tar entry type at {raw_path:?}: {entry_type:?}"
                    )));
                }
                let unix_mode = entry.header().mode().ok();
                let declared_size = entry.size();
                write_entry(
                    &resolved_out_path,
                    entry_type.is_dir(),
                    entry,
                    unix_mode,
                    declared_size,
                    &mut budget,
                )?;
                if entry_type.is_file() {
                    extracted_files.insert(resolved_out_path);
                }
            }
        }
        Ok(None)
    })?;

    create_queued_symlinks(dest_dir, pending_symlinks)?;

    Ok(())
}

/// Verify that a tar.gz archive can be decompressed and parsed to the end.
///
/// Reading every entry and then draining the decoder also verifies the gzip
/// trailer (CRC and original size), so truncated downloads are rejected.
pub(crate) fn validate_tar_gz_archive(archive_path: &Path) -> Result<()> {
    visit_tar_gz::<()>(archive_path, ExtractionLimits::default(), |_| Ok(None))?;
    Ok(())
}

/// Extract tar.gz archive to dest_dir, stripping the top-level directory from the archive.
pub(crate) fn extract_tar_gz_flat(
    archive_path: &Path,
    dest_dir: &Path,
    symlinks: SymlinkPolicy,
    limits: ExtractionLimits,
) -> Result<()> {
    // First pass: find the common top-level directory.
    let mut top_dir_candidate = None;
    let mut top_dir_saw_nested = false;
    let mut top_dir_valid = true;
    visit_tar_gz::<()>(archive_path, limits, |entry| {
        let entry_path = entry
            .path()
            .map_err(|error| AppError::io(error.to_string()))?;
        if let Some(path_str) = entry_path.as_ref().to_str() {
            if let Some(relative) = parse_entry_rel_path(path_str) {
                if let Some(s) = relative.to_str() {
                    scan_common_top_dir(
                        s,
                        &mut top_dir_candidate,
                        &mut top_dir_saw_nested,
                        &mut top_dir_valid,
                    );
                }
            }
        }
        Ok(None)
    })?;

    let top_dir = finalize_common_top_dir(top_dir_candidate, top_dir_saw_nested, top_dir_valid);

    extract_tar_gz_mapped(archive_path, dest_dir, symlinks, limits, |raw_path| {
        let relative = parse_entry_rel_path(raw_path)?;
        let stripped = strip_common_top_dir(&relative, top_dir.as_deref())?;
        Some(dest_dir.join(stripped))
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::fs::{self, OpenOptions};

    struct TestDir(PathBuf);

    impl TestDir {
        fn new(label: &str) -> Result<Self> {
            let path = std::env::temp_dir().join(format!(
                "astrbot-launcher-tar-{}-{}",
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

    fn write_tar_gz(path: &Path, mode: u32, entry: &str) -> Result<()> {
        let file = fs::File::create(path)?;
        let encoder = flate2::write::GzEncoder::new(file, flate2::Compression::default());
        let mut builder = tar::Builder::new(encoder);
        let data = b"hello";
        let mut header = tar::Header::new_gnu();
        header.set_size(data.len() as u64);
        header.set_mode(mode);
        header.set_cksum();
        builder.append_data(&mut header, entry, &data[..])?;
        let encoder = builder.into_inner()?;
        encoder.finish()?;
        Ok(())
    }

    fn long_entry_path() -> String {
        format!("data/{}/hello.txt", "nested".repeat(20))
    }

    #[test]
    fn tar_reader_limits_bytes_consumed_by_the_iterator() -> Result<()> {
        let dir = TestDir::new("metadata-limit")?;
        let path = dir.path().join("ordinary.tar.gz");
        write_tar_gz(&path, 0o644, "data/hello.txt")?;
        let metadata_step = Cell::new(Some(511));
        let mut archive = tar::Archive::new(TarReader {
            decoder: flate2::read::GzDecoder::new(fs::File::open(path)?),
            remaining: ExtractionLimits::default().total_bytes,
            metadata_step: &metadata_step,
        });
        let Some(Err(error)) = archive.entries()?.next() else {
            return Err(AppError::io("expected TAR header read to reach its limit"));
        };
        assert_eq!(error.to_string(), "tar metadata limit exceeded");
        Ok(())
    }

    #[test]
    fn tar_gz_validation_accepts_readable_archive() -> Result<()> {
        let dir = TestDir::new("valid")?;
        let archive = dir.path().join("valid.tar.gz");
        // A long name exercises the builder's GNU long-name extension.
        let entry = long_entry_path();
        write_tar_gz(&archive, 0o644, &entry)?;

        validate_tar_gz_archive(&archive)?;
        Ok(())
    }

    #[test]
    fn tar_gz_validation_rejects_truncated_archive() -> Result<()> {
        let dir = TestDir::new("truncated")?;
        let archive = dir.path().join("truncated.tar.gz");
        write_tar_gz(&archive, 0o644, "data/hello.txt")?;

        let len = fs::metadata(&archive)?.len();
        OpenOptions::new()
            .write(true)
            .open(&archive)?
            .set_len(len - 8)?;

        assert!(validate_tar_gz_archive(&archive).is_err());
        Ok(())
    }

    #[cfg(any(target_os = "macos", target_os = "linux"))]
    #[test]
    fn tar_gz_extraction_preserves_only_ordinary_permissions() -> Result<()> {
        use std::os::unix::fs::PermissionsExt as _;

        let dir = TestDir::new("permissions")?;
        let archive = dir.path().join("permissions.tar.gz");
        write_tar_gz(&archive, 0o7751, "data/hello.txt")?;

        let dest = dir.path().join("extracted");
        extract_tar_gz_mapped(
            &archive,
            &dest,
            SymlinkPolicy::Reject,
            ExtractionLimits::default(),
            |name| Some(dest.join(name)),
        )?;

        let mode = fs::metadata(dest.join("data/hello.txt"))?
            .permissions()
            .mode();
        assert_eq!(mode & 0o7777, 0o751);
        Ok(())
    }
}
