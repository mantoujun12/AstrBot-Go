use std::fs;
use std::path::{Path, PathBuf};

use crate::error::{AppError, Result};
use crate::utils::{fs_ops::unique_sibling_path, log_redact};

use super::extract::{write_entry, OutputBudget};
use super::path::{join_relative_link_target, resolve_within_dir, validate_rel_link_target};

#[derive(Clone, Copy)]
enum SymlinkTargetKind {
    File,
    Dir,
}

pub(super) struct QueuedSymlink {
    out_path: PathBuf,
    target: PathBuf,
}

#[cfg(any(target_os = "macos", target_os = "linux"))]
fn create_symlink(
    target: &Path,
    link_path: &Path,
    _target_kind: Option<SymlinkTargetKind>,
) -> Result<()> {
    std::os::unix::fs::symlink(target, link_path).map_err(|e| {
        AppError::io(format!(
            "failed to create symlink at {}: {e}",
            log_redact::path_name(link_path)
        ))
    })
}

#[cfg(windows)]
fn create_symlink(
    target: &Path,
    link_path: &Path,
    target_kind: Option<SymlinkTargetKind>,
) -> Result<()> {
    let target_kind = target_kind.ok_or_else(|| {
        AppError::io(
            "cannot determine symlink type on Windows when target does not exist in archive",
        )
    })?;
    let result = match target_kind {
        SymlinkTargetKind::Dir => std::os::windows::fs::symlink_dir(target, link_path),
        SymlinkTargetKind::File => std::os::windows::fs::symlink_file(target, link_path),
    };
    result.map_err(|e| {
        AppError::io(format!(
            "failed to create symlink at {}: {e}",
            log_redact::path_name(link_path)
        ))
    })
}

#[cfg(not(any(target_os = "windows", target_os = "macos", target_os = "linux")))]
fn create_symlink(
    _target: &Path,
    _link_path: &Path,
    _target_kind: Option<SymlinkTargetKind>,
) -> Result<()> {
    Err(AppError::io(
        "symlink creation not supported on this platform",
    ))
}

pub(super) fn queue_symlink(out_path: &Path, target: &Path) -> Result<QueuedSymlink> {
    validate_rel_link_target(target, "symlink")?;
    Ok(QueuedSymlink {
        out_path: out_path.to_path_buf(),
        target: target.to_path_buf(),
    })
}

pub(super) fn create_queued_symlinks(dest_dir: &Path, pending: Vec<QueuedSymlink>) -> Result<()> {
    if pending.is_empty() {
        return Ok(());
    }
    let base = dest_dir.canonicalize()?;

    // Reserve every parent before installing any links. A link cannot
    // replace one of these directories or redirect a later output path.
    for item in &pending {
        let parent = link_parent(&item.out_path)?;
        if !parent.starts_with(&base) {
            return Err(AppError::io("symlink parent escapes destination"));
        }
        fs::create_dir_all(parent)?;
    }

    let mut prepared = Vec::with_capacity(pending.len());
    for item in pending {
        let parent = link_parent(&item.out_path)?;
        let relative = join_relative_link_target(&base, parent, &item.target)?;
        let resolved = resolve_within_dir(&base, &relative)?;

        // Store a relative path to the checked destination. Its parent steps
        // come first, through real directories; no later link can change
        // what those steps mean. The remaining steps only descend.
        let mut ancestor = parent;
        let mut target = PathBuf::new();
        while !resolved.starts_with(ancestor) {
            ancestor = link_parent(ancestor)?;
            target.push("..");
        }
        let suffix = resolved
            .strip_prefix(ancestor)
            .map_err(|e| AppError::io(e.to_string()))?;
        if !suffix.as_os_str().is_empty() {
            target.push(suffix);
        }
        if target.as_os_str().is_empty() {
            target.push(".");
        }
        prepared.push((item.out_path, target, resolved));
    }

    for (out_path, target, resolved) in prepared {
        let target_kind = if resolved.is_dir() {
            Some(SymlinkTargetKind::Dir)
        } else if resolved.is_file() {
            Some(SymlinkTargetKind::File)
        } else {
            None
        };
        create_symlink(&target, &out_path, target_kind)?;
    }
    Ok(())
}

fn link_parent(path: &Path) -> Result<&Path> {
    path.parent()
        .ok_or_else(|| AppError::io("symlink entry has no parent directory"))
}

pub(super) fn create_hard_link_entry(
    out_path: &Path,
    resolved_target: &Path,
    budget: &mut OutputBudget,
) -> Result<()> {
    let parent = out_path
        .parent()
        .ok_or_else(|| AppError::io("entry has no parent directory"))?;
    fs::create_dir_all(parent).map_err(|e| {
        AppError::io(format!(
            "failed to create directory {}: {e}",
            log_redact::path_name(parent)
        ))
    })?;
    if let Err(e) = fs::hard_link(resolved_target, out_path) {
        log::warn!("hard_link failed ({e}), falling back to copy");
        let mut source = fs::File::open(resolved_target)?;
        let metadata = source.metadata()?;
        // Write to a sibling so a duplicate destination cannot truncate the
        // source inode (including when an earlier entry hard-linked to it).
        let temp = unique_sibling_path(out_path, "link-copy")?;
        let result = (|| -> Result<()> {
            write_entry(&temp, false, &mut source, None, metadata.len(), budget)?;
            fs::set_permissions(&temp, metadata.permissions())?;
            fs::rename(&temp, out_path)?;
            Ok(())
        })();
        if result.is_err() {
            let _ = fs::remove_file(&temp);
        }
        result?;
    }
    Ok(())
}
