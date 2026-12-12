//! Generate shim scripts that wrap node/npm/npx with the correct environment variables.
//!
//! On Unix, generates `#!/bin/sh` scripts.
//! On Windows, generates `.cmd` and `.ps1` scripts.

use std::ffi::OsString;
use std::path::PathBuf;

use crate::error::{AppError, Result};
use crate::utils::log_redact;
use crate::utils::paths::{
    get_component_dir, get_node_bin_dir, get_node_exe_path, get_nodejs_shim_dir, get_npm_exe_path,
    get_npm_prefix_bin_dir, get_npm_prefix_modules_dir, get_npx_exe_path,
};

/// Tools for which shims are generated.
const SHIM_TOOLS: &[&str] = &["node", "npm", "npx"];

fn dedup_paths_keep_order(paths: &[&std::path::Path]) -> Vec<PathBuf> {
    let mut out: Vec<PathBuf> = Vec::new();
    for p in paths {
        if out.iter().any(|x| x.as_path() == *p) {
            continue;
        }
        out.push(p.to_path_buf());
    }
    out
}

/// Generate shim scripts for node, npm, and npx.
///
/// Each shim sets the provided environment variables, prepends the correct
/// directories to PATH, then exec's the real binary.
/// Returns the shim directory path.
pub fn generate_shims(env_vars: &[(OsString, OsString)]) -> Result<PathBuf> {
    let shim_dir = get_nodejs_shim_dir();
    std::fs::create_dir_all(&shim_dir)
        .map_err(|e| AppError::io(format!("Failed to create shim dir: {}", e)))?;

    let nodejs_dir = get_component_dir("nodejs");
    let npm_prefix = &nodejs_dir;

    // Directories to prepend to PATH inside shims
    let modules_bin = get_npm_prefix_modules_dir(npm_prefix).join(".bin");
    let prefix_bin = get_npm_prefix_bin_dir(npm_prefix);
    let node_bin = get_node_bin_dir(&nodejs_dir);

    // Real binary paths
    let real_node = get_node_exe_path(&nodejs_dir);
    let real_npm = get_npm_exe_path(&nodejs_dir);
    let real_npx = get_npx_exe_path(&nodejs_dir);

    let real_bins: [&std::path::Path; 3] = [&real_node, &real_npm, &real_npx];

    for (tool, real_bin) in SHIM_TOOLS.iter().zip(real_bins.iter()) {
        generate_platform_shims(
            &shim_dir,
            tool,
            real_bin,
            env_vars,
            &modules_bin,
            &prefix_bin,
            &node_bin,
        )?;
    }

    Ok(shim_dir)
}

fn generate_platform_shims(
    shim_dir: &std::path::Path,
    tool: &str,
    real_bin: &std::path::Path,
    env_vars: &[(OsString, OsString)],
    modules_bin: &std::path::Path,
    prefix_bin: &std::path::Path,
    node_bin: &std::path::Path,
) -> Result<()> {
    let path_dirs = dedup_paths_keep_order(&[modules_bin, prefix_bin, node_bin]);

    #[cfg(not(target_os = "windows"))]
    {
        generate_sh_shim(shim_dir, tool, real_bin, env_vars, &path_dirs)?;
    }

    #[cfg(target_os = "windows")]
    {
        generate_cmd_shim(shim_dir, tool, real_bin, env_vars, &path_dirs)?;
        generate_ps1_shim(shim_dir, tool, real_bin, env_vars, &path_dirs)?;
    }

    Ok(())
}

// ── Unix: sh shim ──────────────────────────────────────────────────────────

#[cfg(not(target_os = "windows"))]
fn generate_sh_shim(
    shim_dir: &std::path::Path,
    tool: &str,
    real_bin: &std::path::Path,
    env_vars: &[(OsString, OsString)],
    path_dirs: &[PathBuf],
) -> Result<()> {
    use std::io::Write as _;
    use std::os::unix::ffi::OsStrExt as _;
    use std::os::unix::fs::{OpenOptionsExt as _, PermissionsExt as _};

    use crate::utils::fs_ops::unique_sibling_path;

    let mut script = String::from("#!/bin/sh\n");

    // Export environment variables
    for (key, val) in env_vars {
        let key_str = String::from_utf8_lossy(key.as_bytes());
        let val_str = String::from_utf8_lossy(val.as_bytes());
        script.push_str(&format!(
            "export {}='{}'\n",
            key_str,
            shell_escape(&val_str)
        ));
    }

    // Prepend PATH
    script.push_str("export PATH=");
    for (i, dir) in path_dirs.iter().enumerate() {
        if i > 0 {
            script.push(':');
        }
        script.push('\'');
        script.push_str(&shell_escape(&dir.display().to_string()));
        script.push('\'');
    }
    script.push_str(":\"$PATH\"\n");

    // exec real binary
    script.push_str(&format!(
        "exec '{}' \"$@\"\n",
        shell_escape(&real_bin.display().to_string()),
    ));

    let path = shim_dir.join(tool);
    // The script may contain private registry settings. Write to a new
    // owner-only file, then replace the old shim without reusing its mode.
    let temp = unique_sibling_path(&path, "shim")?;
    let mut file = std::fs::OpenOptions::new()
        .write(true)
        .create_new(true)
        .mode(0o600)
        .open(&temp)
        .map_err(|e| {
            AppError::io(format!(
                "Failed to create shim {}: {}",
                log_redact::path_name(&path),
                e
            ))
        })?;
    if let Err(e) = file
        .write_all(script.as_bytes())
        .and_then(|()| file.set_permissions(std::fs::Permissions::from_mode(0o700)))
        .and_then(|()| std::fs::rename(&temp, &path))
    {
        let _ = std::fs::remove_file(&temp);
        return Err(AppError::io(format!(
            "Failed to write shim {}: {}",
            log_redact::path_name(&path),
            e
        )));
    }

    Ok(())
}

// ── Windows: cmd shim ──────────────────────────────────────────────────────

#[cfg(target_os = "windows")]
fn generate_cmd_shim(
    shim_dir: &std::path::Path,
    tool: &str,
    real_bin: &std::path::Path,
    env_vars: &[(OsString, OsString)],
    path_dirs: &[PathBuf],
) -> Result<()> {
    let mut script = String::from("@echo off\r\nsetlocal DisableDelayedExpansion\r\n");

    for (key, val) in env_vars {
        // The caller supplies fixed environment variable names.
        let key_str = key.to_string_lossy();
        let val_str = cmd_quoted_literal(&val.to_string_lossy())?;
        script.push_str(&format!("set \"{}={}\"\r\n", key_str, val_str));
    }

    let mut path_prefix = String::new();
    for (i, dir) in path_dirs.iter().enumerate() {
        if i > 0 {
            path_prefix.push(';');
        }
        path_prefix.push_str(&cmd_quoted_literal(&dir.to_string_lossy())?);
    }
    script.push_str(&format!("set \"PATH={};%PATH%\"\r\n", path_prefix));

    let real_bin = cmd_quoted_literal(&real_bin.to_string_lossy())?;
    script.push_str(&format!("\"{}\" %*\r\n", real_bin));

    let path = shim_dir.join(format!("{}.cmd", tool));
    std::fs::write(&path, &script).map_err(|e| {
        AppError::io(format!(
            "Failed to write shim {}: {}",
            log_redact::path_name(&path),
            e
        ))
    })?;

    Ok(())
}

#[cfg(any(target_os = "windows", test))]
fn cmd_quoted_literal(value: &str) -> Result<String> {
    // Keep data within one quoted batch token. DisableDelayedExpansion keeps
    // exclamation marks literal; percent signs still need batch escaping.
    if value.contains('"') || value.chars().any(char::is_control) {
        return Err(AppError::config(
            "Windows Node.js shims cannot use values containing double quotes or control characters",
        ));
    }
    Ok(value.replace('%', "%%"))
}

// ── Windows: ps1 shim ──────────────────────────────────────────────────────

#[cfg(target_os = "windows")]
fn generate_ps1_shim(
    shim_dir: &std::path::Path,
    tool: &str,
    real_bin: &std::path::Path,
    env_vars: &[(OsString, OsString)],
    path_dirs: &[PathBuf],
) -> Result<()> {
    // A UTF-8 BOM makes Windows PowerShell read Unicode literals correctly.
    let mut script = String::from("\u{feff}");

    for (key, val) in env_vars {
        let key_str = key.to_string_lossy();
        let val_str = val.to_string_lossy();
        script.push_str(&format!(
            "$env:{} = '{}'\r\n",
            key_str,
            ps1_single_quoted_literal(&val_str)
        ));
    }

    let mut path_prefix = String::new();
    for (i, dir) in path_dirs.iter().enumerate() {
        if i > 0 {
            path_prefix.push(';');
        }
        path_prefix.push_str(&ps1_single_quoted_literal(&dir.to_string_lossy()));
    }
    // Keep a trailing ';' so the concatenation is always well-formed.
    script.push_str(&format!("$env:PATH = '{};' + $env:PATH\r\n", path_prefix));

    script.push_str(&format!(
        "& '{}' @args\r\n",
        ps1_single_quoted_literal(&real_bin.to_string_lossy())
    ));

    let path = shim_dir.join(format!("{}.ps1", tool));
    std::fs::write(&path, &script).map_err(|e| {
        AppError::io(format!(
            "Failed to write shim {}: {}",
            log_redact::path_name(&path),
            e
        ))
    })?;

    Ok(())
}

#[cfg(any(target_os = "windows", test))]
fn ps1_single_quoted_literal(value: &str) -> String {
    let mut literal = String::with_capacity(value.len());
    for ch in value.chars() {
        // PowerShell also recognizes the four typographic single quotes.
        if matches!(ch, '\'' | '\u{2018}' | '\u{2019}' | '\u{201a}' | '\u{201b}') {
            literal.push(ch);
        }
        literal.push(ch);
    }
    literal
}

// ── Helpers ────────────────────────────────────────────────────────────────

#[cfg(not(target_os = "windows"))]
fn shell_escape(s: &str) -> String {
    s.replace('\'', "'\\''")
}

#[cfg(all(test, unix))]
mod tests {
    use super::*;
    use std::fs;
    use std::os::unix::fs::PermissionsExt as _;
    use std::path::Path;

    #[test]
    fn unix_shim_is_private_on_creation_and_legacy_replacement() -> Result<()> {
        let dir = std::env::temp_dir().join(format!("astrbot-node-shim-{}", uuid::Uuid::new_v4()));
        fs::create_dir(&dir)?;
        let result = (|| -> Result<_> {
            let path = dir.join("npm");
            let registry = "https://example.invalid/private-registry";
            let env_vars = [("npm_config_registry".into(), registry.into())];
            let real_bin = Path::new("/bin/sh");

            generate_sh_shim(&dir, "npm", real_bin, &env_vars, &[])?;
            let new_mode = fs::metadata(&path)?.permissions().mode() & 0o777;

            fs::write(&path, "old wrapper")?;
            fs::set_permissions(&path, fs::Permissions::from_mode(0o755))?;
            generate_sh_shim(&dir, "npm", real_bin, &env_vars, &[])?;
            let replaced_mode = fs::metadata(&path)?.permissions().mode() & 0o777;
            let output = std::process::Command::new(&path)
                .args(["-c", r#"printf '%s' "$npm_config_registry""#])
                .output()?;
            Ok((new_mode, replaced_mode, output))
        })();
        let cleanup = fs::remove_dir_all(&dir);
        let (new_mode, replaced_mode, output) = result?;
        cleanup?;
        assert_eq!(new_mode, 0o700);
        assert_eq!(replaced_mode, 0o700);
        assert!(output.status.success());
        assert_eq!(output.stdout, b"https://example.invalid/private-registry");
        Ok(())
    }
}

#[cfg(test)]
mod tests {
    use super::{cmd_quoted_literal, ps1_single_quoted_literal};
    use crate::error::Result;

    #[test]
    fn cmd_literals_reject_quote_and_line_breaks() {
        for value in ["a\"b", "a\rb", "a\nb", "a\0b"] {
            assert!(cmd_quoted_literal(value).is_err());
        }
    }

    #[test]
    fn cmd_literals_preserve_registry_url_syntax() -> Result<()> {
        assert_eq!(
            cmd_quoted_literal("https://registry.example/a%20b?flag=1&name=hi!")?,
            "https://registry.example/a%%20b?flag=1&name=hi!"
        );
        Ok(())
    }

    #[test]
    fn powershell_literals_escape_typographic_quotes() {
        assert_eq!(ps1_single_quoted_literal("a'‘’‚‛b"), "a''‘‘’’‚‚‛‛b");
    }
}
