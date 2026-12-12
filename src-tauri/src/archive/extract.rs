use std::fs;
use std::io::{self, Read};
use std::path::Path;

use crate::error::{AppError, Result};
use crate::utils::log_redact;

// Shared by runtime packages and instance backups, which can contain large files.
const MAX_ENTRY_BYTES: u64 = 1 << 30;
const MAX_ARCHIVE_BYTES: u64 = 4 << 30;

pub(super) struct ExtractionBudget {
    entry_limit: u64,
    remaining: u64,
}

impl Default for ExtractionBudget {
    fn default() -> Self {
        Self::new(MAX_ENTRY_BYTES, MAX_ARCHIVE_BYTES)
    }
}

impl ExtractionBudget {
    pub(super) fn new(entry_limit: u64, total_limit: u64) -> Self {
        Self {
            entry_limit,
            remaining: total_limit,
        }
    }

    fn check_size(&self, size: u64) -> Result<()> {
        let limit = self.entry_limit.min(self.remaining);
        if size > limit {
            return Err(AppError::io(format!(
                "archive entry size {size} exceeds extraction limit of {limit} bytes",
            )));
        }
        Ok(())
    }

    pub(super) fn copy_entry(
        &mut self,
        reader: &mut impl Read,
        writer: &mut impl io::Write,
        size: u64,
    ) -> Result<()> {
        self.check_size(size)?;

        let written = io::copy(&mut reader.by_ref().take(size), writer)?;
        if written != size {
            return Err(AppError::io(format!(
                "archive entry size mismatch: expected {size} bytes, wrote {written} bytes",
            )));
        }

        // Take's EOF is artificial. Check the real EOF (including any decoder
        // integrity error) without passing an excess byte to the destination.
        if reader.take(1).read(&mut [0])? != 0 {
            return Err(AppError::io(format!(
                "archive entry exceeds its declared size of {size} bytes",
            )));
        }

        self.remaining -= written;
        Ok(())
    }
}

pub(super) fn write_entry<R>(
    budget: &mut ExtractionBudget,
    out_path: &Path,
    is_dir: bool,
    reader: &mut R,
    unix_mode: Option<u32>,
    declared_size: u64,
) -> Result<()>
where
    R: io::Read,
{
    if is_dir {
        fs::create_dir_all(out_path).map_err(|e| {
            AppError::io(format!(
                "failed to create directory {}: {e}",
                log_redact::path_name(out_path)
            ))
        })?;
        return Ok(());
    }

    budget.check_size(declared_size)?;
    if let Some(parent) = out_path.parent() {
        fs::create_dir_all(parent).map_err(|e| {
            AppError::io(format!(
                "failed to create directory {}: {e}",
                log_redact::path_name(parent)
            ))
        })?;
    }

    let mut outfile =
        fs::File::create(out_path).map_err(|error| AppError::io(error.to_string()))?;
    budget.copy_entry(reader, &mut outfile, declared_size)?;
    #[cfg(any(target_os = "macos", target_os = "linux"))]
    if let Some(mode) = unix_mode {
        use std::os::unix::fs::PermissionsExt as _;
        fs::set_permissions(out_path, fs::Permissions::from_mode(mode)).map_err(|e| {
            AppError::io(format!(
                "failed to set permissions on {}: {e}",
                log_redact::path_name(out_path)
            ))
        })?;
    }
    #[cfg(not(any(target_os = "macos", target_os = "linux")))]
    let _ = unix_mode;
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn copy_rejects_oversized_entries_before_writing_and_allows_exact_limits() -> Result<()> {
        let mut budget = ExtractionBudget::new(3, 5);
        let mut output = Vec::new();

        assert!(budget
            .copy_entry(&mut &b"abcd"[..], &mut output, 4)
            .is_err());
        assert!(output.is_empty());

        budget.copy_entry(&mut &b"abc"[..], &mut output, 3)?;
        assert!(budget.copy_entry(&mut &b"def"[..], &mut output, 3).is_err());
        assert_eq!(output, b"abc");

        budget.copy_entry(&mut &b"de"[..], &mut output, 2)?;
        assert_eq!(output, b"abcde");
        Ok(())
    }

    #[test]
    fn copy_rejects_an_understated_size_without_writing_the_excess() {
        let mut budget = ExtractionBudget::new(4, 8);
        let mut output = Vec::new();

        assert!(budget
            .copy_entry(&mut &b"abcd"[..], &mut output, 3)
            .is_err());
        assert_eq!(output, b"abc");
    }
}
