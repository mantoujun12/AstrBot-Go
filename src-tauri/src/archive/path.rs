use std::path::{Component, Path, PathBuf};
use std::{fs, io};

use crate::error::{AppError, Result};
use crate::utils::archive_path::{
    has_windows_drive_prefix, normalize_entry_path, parse_entry_rel_path,
};

fn first_segment(path: &str) -> Option<&str> {
    path.split('/').next()
}

fn escaping_path() -> AppError {
    AppError::io("archive contains path escaping destination — not a legitimate archive")
}

/// Resolve an existing path or a missing suffix within the destination.
pub(crate) fn resolve_within_dir(base_dir: &Path, path: &Path) -> Result<PathBuf> {
    let base = base_dir.canonicalize()?;
    let relative = if path.is_absolute() {
        path.strip_prefix(base_dir)
            .or_else(|_| path.strip_prefix(&base))
            .map_err(|_| escaping_path())?
    } else {
        path
    };
    let mut resolved = base.clone();
    let mut missing = false;
    let mut components = relative.components().peekable();
    while let Some(component) = components.next() {
        match component {
            Component::CurDir => {}
            Component::Normal(name) => {
                // Do not let PathBuf::push reinterpret a segment as a drive
                // prefix or let Win32 normalize an ambiguous component.
                #[cfg(windows)]
                if name.to_string_lossy().contains(':')
                    || name.to_string_lossy().ends_with(['.', ' '])
                {
                    return Err(escaping_path());
                }
                resolved.push(name);
                if !missing {
                    match fs::symlink_metadata(&resolved) {
                        Ok(_) => {
                            resolved = resolved.canonicalize()?;
                            if !resolved.starts_with(&base) {
                                return Err(escaping_path());
                            }
                            if components.peek().is_some() && !resolved.is_dir() {
                                return Err(AppError::io("path component is not a directory"));
                            }
                        }
                        Err(error) if error.kind() == io::ErrorKind::NotFound => missing = true,
                        Err(error) => return Err(error.into()),
                    }
                }
            }
            Component::ParentDir if !missing && resolved != base => {
                // Resolve the preceding component before processing "..".
                resolved.pop();
            }
            _ => return Err(escaping_path()),
        }
    }

    Ok(resolved)
}

/// Join a link target without normalizing parent steps in a verbatim path
/// (Windows canonical paths use a verbatim prefix).
pub(super) fn join_relative_link_target(
    canonical_base: &Path,
    parent: &Path,
    target: &Path,
) -> Result<PathBuf> {
    let parent = parent
        .strip_prefix(canonical_base)
        .map_err(|_| escaping_path())?;
    Ok(parent.join(target))
}

/// Verify that a removal names a real directory below its collection root.
pub(crate) fn resolve_dir_for_removal(base: &Path, path: &Path) -> Result<PathBuf> {
    let resolved = resolve_within_dir(base, path)?;
    if resolved == base.canonicalize()?
        || !fs::symlink_metadata(base)?.is_dir()
        || !fs::symlink_metadata(path)?.is_dir()
    {
        return Err(AppError::io(
            "refusing to remove a collection root or directory alias",
        ));
    }
    Ok(resolved)
}

pub(super) fn has_windows_path_prefix(path: &Path) -> bool {
    path.components()
        .any(|component| matches!(component, Component::Prefix(_)))
        || path.to_str().map(has_windows_drive_prefix).unwrap_or(false)
}

pub(super) fn validate_rel_link_target(target: &Path, kind: &str) -> Result<()> {
    if target.as_os_str().is_empty() {
        return Err(AppError::io(format!("{kind} target path is empty")));
    }
    if target.has_root() {
        return Err(AppError::io(format!(
            "absolute {kind} targets are not allowed in archives",
        )));
    }
    if has_windows_path_prefix(target) {
        return Err(AppError::io(format!(
            "{kind} target uses unsupported Windows path prefix",
        )));
    }
    Ok(())
}

pub(super) fn scan_common_top_dir(
    path: &str,
    candidate: &mut Option<String>,
    saw_nested: &mut bool,
    valid: &mut bool,
) {
    if !*valid {
        return;
    }

    let normalized = normalize_entry_path(path);

    let Some(first) = first_segment(&normalized) else {
        *valid = false;
        return;
    };

    if first.is_empty() {
        *valid = false;
        return;
    }

    if normalized.contains('/') {
        *saw_nested = true;
    }

    match candidate.as_deref() {
        None => *candidate = Some(first.to_string()),
        Some(existing) if existing == first => {}
        Some(_) => *valid = false,
    }
}

pub(super) fn finalize_common_top_dir(
    candidate: Option<String>,
    saw_nested: bool,
    valid: bool,
) -> Option<String> {
    if valid && saw_nested {
        candidate
    } else {
        None
    }
}

pub(super) fn detect_common_top_dir<'a, I>(paths: I) -> Option<String>
where
    I: IntoIterator<Item = &'a str>,
{
    let mut top_dir_candidate = None;
    let mut top_dir_saw_nested = false;
    let mut top_dir_valid = true;

    for path in paths {
        if let Some(relative) = parse_entry_rel_path(path) {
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

    finalize_common_top_dir(top_dir_candidate, top_dir_saw_nested, top_dir_valid)
}

/// Strip the common top-level directory from a relative path, if present.
pub(super) fn strip_common_top_dir(relative: &Path, top_dir: Option<&str>) -> Option<PathBuf> {
    let Some(top) = top_dir else {
        return Some(relative.to_path_buf());
    };

    let stripped = relative.strip_prefix(top).ok()?;
    if stripped.as_os_str().is_empty() {
        None
    } else {
        Some(stripped.to_path_buf())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    struct TestDir(PathBuf);

    impl TestDir {
        fn new() -> Result<Self> {
            let path = std::env::temp_dir().join(format!(
                "astrbot-launcher-archive-path-{}",
                uuid::Uuid::new_v4()
            ));
            std::fs::create_dir_all(&path)?;
            Ok(Self(path))
        }

        fn path(&self) -> &Path {
            &self.0
        }
    }

    impl Drop for TestDir {
        fn drop(&mut self) {
            let _ = std::fs::remove_dir_all(&self.0);
        }
    }

    #[test]
    fn resolve_within_dir_rejects_escape_and_accepts_children() -> Result<()> {
        let dir = TestDir::new()?;
        let base = dir.path();

        let escaped = base.join("..").join("escape.txt");
        assert!(resolve_within_dir(base, &escaped).is_err());

        let inside = base.join("data").join("config.json");
        let resolved = resolve_within_dir(base, &inside)?;
        assert!(resolved.starts_with(base.canonicalize()?));
        Ok(())
    }

    #[test]
    fn resolve_within_dir_rejects_absolute_sibling_paths() -> Result<()> {
        let dir = TestDir::new()?;
        let base = dir.path().join("base");
        let sibling = dir.path().join("sibling");
        std::fs::create_dir_all(&base)?;
        std::fs::create_dir_all(&sibling)?;

        let sibling_file = sibling.join("escape.txt");
        std::fs::write(&sibling_file, b"escaped")?;

        assert!(resolve_within_dir(&base, &sibling_file).is_err());

        let inside = base.join("data").join("config.json");
        let resolved = resolve_within_dir(&base, &inside)?;
        assert!(resolved.starts_with(base.canonicalize()?));
        Ok(())
    }

    #[cfg(unix)]
    #[test]
    fn resolve_parent_after_following_directory_symlink() -> Result<()> {
        use std::os::unix::fs::symlink;

        let dir = TestDir::new()?;
        let base = dir.path().canonicalize()?;
        fs::create_dir_all(base.join("real/nested"))?;
        symlink("real/nested", base.join("alias"))?;

        assert_eq!(
            resolve_within_dir(&base, Path::new("alias/../file"))?,
            base.join("real/file")
        );
        assert!(resolve_dir_for_removal(&base, &base.join("alias")).is_err());
        Ok(())
    }

    #[test]
    fn link_targets_reject_absolute_and_windows_prefixed_paths() {
        assert!(validate_rel_link_target(Path::new(""), "symlink").is_err());
        assert!(validate_rel_link_target(Path::new("C:\\Windows\\System32"), "symlink").is_err());
        assert!(
            validate_rel_link_target(Path::new("data").join("file").as_path(), "symlink").is_ok()
        );
    }

    #[test]
    fn detect_common_top_dir_requires_one_nested_top_level_dir() {
        assert_eq!(
            detect_common_top_dir(["AstrBot/config.json", "AstrBot\\bot/data.py"]),
            Some("AstrBot".to_string())
        );
        // Flat entries without a top-level directory are not rewritten.
        assert_eq!(detect_common_top_dir(["config.json", "bot/data.py"]), None);
        // Mixed top-level entries invalidate the candidate.
        assert_eq!(
            detect_common_top_dir(["AstrBot/config.json", "other/config.json"]),
            None
        );
    }

    #[test]
    fn strip_common_top_dir_removes_top_and_drops_top_only_entries() {
        assert_eq!(
            strip_common_top_dir(Path::new("AstrBot/bot/data/config.json"), Some("AstrBot")),
            Some(Path::new("bot").join("data").join("config.json"))
        );
        assert_eq!(
            strip_common_top_dir(Path::new("bot/data"), None),
            Some(Path::new("bot").join("data"))
        );
        assert_eq!(
            strip_common_top_dir(Path::new("AstrBot"), Some("AstrBot")),
            None
        );
    }
}
