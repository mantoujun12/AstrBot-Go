use std::env::consts::{ARCH, OS};

pub fn get_python_arch_target() -> Result<&'static str, String> {
    match (OS, ARCH) {
        ("windows", "x86_64") => Ok("x86_64-pc-windows-msvc"),
        ("windows", "aarch64") => Ok("x86_64-pc-windows-msvc"),
        ("linux", "x86_64") => Ok("x86_64-unknown-linux-gnu"),
        ("linux", "aarch64") => Ok("aarch64-unknown-linux-gnu"),
        ("linux", "arm") => Ok("armv7-unknown-linux-gnueabihf"),
        ("macos", "x86_64") => Ok("x86_64-apple-darwin"),
        ("macos", "aarch64") => Ok("aarch64-apple-darwin"),
        _ => Err(format!("Unsupported platform: {OS} {ARCH}")),
    }
}

/// Python 3.10 was removed from python-build-standalone starting with 20261013.
/// Use its final build instead of looking in a moving latest-release window.
pub fn get_python310_asset() -> Result<(String, String), String> {
    let arch_target = get_python_arch_target()?;
    let version = "3.10.22";
    let release = "20261009";
    let url = format!(
        "https://github.com/astral-sh/python-build-standalone/releases/download/{release}/cpython-{version}%2B{release}-{arch_target}-install_only_stripped.tar.gz"
    );
    Ok((url, version.to_string()))
}

pub fn is_linux() -> bool {
    OS == "linux"
}

/// Get the Node.js OS and architecture identifiers for the current platform.
pub fn get_nodejs_os_arch() -> Result<(&'static str, &'static str), String> {
    let os = match OS {
        "linux" => "linux",
        "macos" => "darwin",
        "windows" => "win",
        _ => return Err(format!("Unsupported OS for Node.js: {OS}")),
    };
    let arch = match ARCH {
        "x86_64" => "x64",
        "aarch64" => "arm64",
        "arm" => "armv7l",
        _ => return Err(format!("Unsupported architecture for Node.js: {ARCH}")),
    };
    Ok((os, arch))
}

/// Get uv release archive filename for current platform.
pub fn get_uv_archive_name() -> Result<&'static str, String> {
    match (OS, ARCH) {
        ("windows", "x86_64") => Ok("uv-x86_64-pc-windows-msvc.zip"),
        ("windows", "aarch64") => Ok("uv-aarch64-pc-windows-msvc.zip"),
        ("linux", "x86_64") => Ok("uv-x86_64-unknown-linux-gnu.tar.gz"),
        ("linux", "aarch64") => Ok("uv-aarch64-unknown-linux-gnu.tar.gz"),
        ("macos", "x86_64") => Ok("uv-x86_64-apple-darwin.tar.gz"),
        ("macos", "aarch64") => Ok("uv-aarch64-apple-darwin.tar.gz"),
        _ => Err(format!("Unsupported platform for uv: {OS} {ARCH}")),
    }
}
