use std::fs;
use std::io;
use std::path::Path;

use crate::error::{AppError, Result};
use crate::utils::log_redact;

pub(super) fn write_entry<R>(
    out_path: &Path,
    is_dir: bool,
    reader: &mut R,
    unix_mode: Option<u32>,
    declared_size: Option<u64>,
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
    if let Some(expected_size) = declared_size {
        let mut limited = io::Read::take(&mut *reader, expected_size);
        let written = io::copy(&mut limited, &mut outfile)
            .map_err(|error| AppError::io(error.to_string()))?;
        if written != expected_size {
            return Err(AppError::io(format!(
                "archive entry size mismatch: expected {expected_size} bytes, wrote {written} bytes",
            )));
        }
        // Read through EOF to validate the decoder's checksum and reject excess
        // output without writing it to disk.
        if reader.read(&mut [0; 1])? != 0 {
            return Err(AppError::io("archive entry exceeds its declared size"));
        }
    } else {
        io::copy(reader, &mut outfile)?;
    }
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
