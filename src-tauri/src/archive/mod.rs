//! Shared archive extraction utilities.

mod extract;
mod links;
mod path;
mod tar_gz;
mod zip_ops;

#[derive(Debug, Clone, Copy)]
pub(crate) enum ArchiveFormat {
    Zip,
    TarGz,
}

pub(crate) use extract::{read_archive_text, ExtractionLimits};
pub(crate) use path::{resolve_dir_for_removal, resolve_within_dir};
pub(crate) use tar_gz::{
    extract_tar_gz_flat, extract_tar_gz_mapped, validate_tar_gz_archive, visit_tar_gz,
};
pub(crate) use zip_ops::{extract_zip_flat, extract_zip_mapped, validate_zip_archive};

/// Only archives published as a whole tree may retain relative symlinks.
#[derive(Clone, Copy)]
pub(crate) enum SymlinkPolicy {
    Reject,
    AllowContained,
}

impl SymlinkPolicy {
    fn check(self) -> crate::error::Result<()> {
        match self {
            Self::Reject => Err(crate::error::AppError::io(
                "symlinks are not allowed in this archive",
            )),
            Self::AllowContained => Ok(()),
        }
    }
}
