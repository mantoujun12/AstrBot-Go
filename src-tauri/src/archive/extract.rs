use std::fs;
use std::io;
use std::path::Path;

use crate::error::{AppError, Result};
use crate::utils::log_redact;

/// Upper bounds for one archive extraction.
#[derive(Clone, Copy)]
pub(crate) struct ExtractionLimits {
    pub(crate) entry_bytes: u64,
    pub(crate) total_bytes: u64,
}

impl ExtractionLimits {
    /// Lower the total allowance, keeping the entry limit.
    pub(crate) fn capped_total(self, total_bytes: u64) -> Self {
        Self {
            total_bytes: self.total_bytes.min(total_bytes),
            ..self
        }
    }
}

impl Default for ExtractionLimits {
    fn default() -> Self {
        Self {
            entry_bytes: 4 << 30,
            total_bytes: 16 << 30,
        }
    }
}

/// Remaining allowance for the entries written by one extraction.
pub(super) struct OutputBudget {
    entry_limit: u64,
    remaining: u64,
}

impl OutputBudget {
    pub(super) fn new(limits: ExtractionLimits) -> Self {
        Self {
            entry_limit: limits.entry_bytes,
            remaining: limits.total_bytes,
        }
    }

    pub(super) fn reserve(&mut self, size: u64) -> Result<()> {
        if size > self.entry_limit {
            return Err(AppError::io(format!(
                "archive entry exceeds the {} byte limit",
                self.entry_limit
            )));
        }
        self.remaining = self
            .remaining
            .checked_sub(size)
            .ok_or_else(|| AppError::io("archive exceeds the total expansion limit"))?;
        Ok(())
    }
}

/// Unlike Read::take alone, report excess data and still let a decoder check
/// its checksum at EOF. The probe byte is never returned to the caller.
pub(super) fn read_bounded(
    reader: &mut impl io::Read,
    buf: &mut [u8],
    remaining: &mut u64,
) -> io::Result<usize> {
    if buf.is_empty() {
        return Ok(0);
    }
    if *remaining == 0 {
        return match reader.read(&mut [0])? {
            0 => Ok(0),
            _ => Err(io::Error::other("archive expansion limit exceeded")),
        };
    }
    let len = (*remaining).min(buf.len() as u64) as usize;
    let read = reader.read(&mut buf[..len])?;
    *remaining -= read as u64;
    Ok(read)
}

pub(crate) fn read_archive_text(
    mut reader: impl io::Read,
    declared_size: u64,
    entry_limit: u64,
) -> Result<String> {
    if declared_size > entry_limit {
        return Err(AppError::io(format!(
            "archive text entry exceeds the {entry_limit} byte limit"
        )));
    }
    let mut bounded = BoundedReader {
        reader: &mut reader,
        remaining: declared_size,
    };
    let mut text = String::new();
    io::Read::read_to_string(&mut bounded, &mut text)?;
    if bounded.remaining != 0 {
        return Err(AppError::io("archive text entry size mismatch"));
    }
    Ok(text)
}

struct BoundedReader<'a, R> {
    reader: &'a mut R,
    remaining: u64,
}

impl<R: io::Read> io::Read for BoundedReader<'_, R> {
    fn read(&mut self, buf: &mut [u8]) -> io::Result<usize> {
        read_bounded(self.reader, buf, &mut self.remaining)
    }
}

pub(super) fn write_entry<R>(
    out_path: &Path,
    is_dir: bool,
    reader: &mut R,
    unix_mode: Option<u32>,
    declared_size: u64,
    budget: &mut OutputBudget,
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

    budget.reserve(declared_size)?;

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
    let written = io::copy(
        &mut BoundedReader {
            reader,
            remaining: declared_size,
        },
        &mut outfile,
    )?;
    if written != declared_size {
        return Err(AppError::io(format!(
            "archive entry size mismatch: expected {declared_size} bytes, wrote {written} bytes",
        )));
    }
    #[cfg(any(target_os = "macos", target_os = "linux"))]
    if let Some(mode) = unix_mode {
        use std::os::unix::fs::PermissionsExt as _;
        // Keep ordinary permissions, including executable bits, but strip special mode bits.
        let mode = mode & 0o777;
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
    fn output_budget_rejects_the_next_file_before_creating_it() -> Result<()> {
        let dir = std::env::temp_dir().join(format!("astrbot-budget-{}", uuid::Uuid::new_v4()));
        let mut budget = OutputBudget::new(ExtractionLimits {
            entry_bytes: 2,
            total_bytes: 3,
        });
        let first = dir.join("first");
        let second = dir.join("second");
        let result = (|| {
            write_entry(&first, false, &mut &b"ab"[..], None, 2, &mut budget)?;
            assert!(write_entry(&second, false, &mut &b"cd"[..], None, 2, &mut budget).is_err());
            assert!(!second.exists());
            Ok(())
        })();
        let _ = fs::remove_dir_all(dir);
        result
    }

    #[test]
    fn bounded_text_rejects_excess_bytes_instead_of_truncating() -> Result<()> {
        assert_eq!(read_archive_text(&b"abc"[..], 3, 3)?, "abc");
        assert!(read_archive_text(&b"abc"[..], 2, 3).is_err());
        assert!(read_archive_text(&b"abc"[..], 3, 2).is_err());
        Ok(())
    }
}
