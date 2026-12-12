mod common;
mod node_shim;
mod nodejs;
mod python;
mod registry;
mod types;
mod update_check;
mod uv;
mod version;

use std::env;
use std::ffi::OsString;
use std::path::Path;
use std::sync::Mutex;

use tauri::AppHandle;

use crate::config::load_config;
use crate::error::{AppError, Result};
use crate::utils::paths::{get_component_dir, get_node_exe_path, get_nodejs_shim_dir};

pub use node_shim::generate_shims;
pub use nodejs::build_nodejs_env_vars;
pub use python::{create_venv, get_python_for_version, pip_install_requirements};
pub use types::{ComponentActionResult, ComponentId, ComponentsSnapshot, RuntimeStatus};
pub use update_check::{
    check_component_updates, init_component_updates_cache, ComponentUpdateCheckResult,
};
pub use uv::{clear_uv_cache, is_uv_installed, uv_sync};

/// Serializes snapshot version probing against component directory mutations
/// (install extraction, uninstall removal): a running executable would block
/// directory removal or extraction on Windows.
static COMPONENT_LOCK: Mutex<()> = Mutex::new(());

use types::ComponentStatus;

/// Build a snapshot of all component statuses.
pub fn build_components_snapshot() -> ComponentsSnapshot {
    // Probes below launch executables; keep them off directory mutations.
    let _guard = COMPONENT_LOCK.lock().unwrap_or_else(|p| p.into_inner());

    let components = registry::COMPONENT_DESCRIPTORS
        .iter()
        .map(|descriptor| {
            let id = descriptor.id;
            ComponentStatus {
                id: id.dir_name().to_string(),
                installed: (descriptor.is_installed)(),
                display_name: id.display_name().to_string(),
                description: descriptor.description.to_string(),
                runtimes: build_runtime_statuses(id),
            }
        })
        .collect();

    ComponentsSnapshot { components }
}

/// Build per-runtime statuses (id, label, installed, detected version) for a
/// component.
fn build_runtime_statuses(id: ComponentId) -> Vec<RuntimeStatus> {
    match id {
        ComponentId::Python => python::RUNTIME_VERSIONS
            .iter()
            .map(|(runtime, label)| RuntimeStatus {
                id: (*runtime).to_string(),
                label: (*label).to_string(),
                installed: python::is_runtime_installed(runtime),
                version: version::cached_runtime_version(&format!("python/{}", runtime), || {
                    python::runtime_version(runtime)
                }),
            })
            .collect(),
        ComponentId::Nodejs => vec![RuntimeStatus {
            id: "nodejs".to_string(),
            label: ComponentId::Nodejs.display_name().to_string(),
            installed: nodejs::is_nodejs_installed(),
            version: version::cached_runtime_version(
                "nodejs/nodejs",
                nodejs::detect_nodejs_version,
            ),
        }],
        ComponentId::UV => vec![RuntimeStatus {
            id: "uv".to_string(),
            label: ComponentId::UV.display_name().to_string(),
            installed: uv::is_uv_installed(),
            version: version::cached_runtime_version("uv/uv", uv::detect_uv_version),
        }],
    }
}

/// Install a component by id, dispatching to the appropriate sub-module.
pub async fn install_component(
    id: ComponentId,
    app_handle: Option<&AppHandle>,
) -> Result<ComponentActionResult> {
    let client = common::runtime_client(load_config().ok().as_deref())?;
    log::info!("Installing component {:?}", id);
    let result = match id {
        ComponentId::Python => python::install_component(&client, app_handle).await,
        ComponentId::Nodejs => nodejs::install_nodejs(&client, app_handle).await,
        ComponentId::UV => uv::install_uv(&client, app_handle).await,
    };

    match &result {
        Ok(_) => log::info!("Component {:?} installed successfully", id),
        Err(e) => log::error!("Failed to install component {:?}: {}", id, e),
    }

    version::invalidate_version_cache();
    result
}

/// Uninstall a component by id, dispatching to the appropriate sub-module.
pub fn uninstall_component(id: ComponentId) -> Result<ComponentActionResult> {
    // Directory removal must not overlap snapshot probes (Windows locks
    // in-use executables). Runs on a blocking thread in the caller.
    let _guard = COMPONENT_LOCK.lock().unwrap_or_else(|p| p.into_inner());

    log::info!("Uninstalling component {:?}", id);
    let result = match id {
        ComponentId::Python => python::uninstall_component(),
        ComponentId::Nodejs => nodejs::uninstall_nodejs(),
        ComponentId::UV => uv::uninstall_uv(),
    };

    match &result {
        Ok(msg) => log::info!("Component {:?} uninstalled: {}", id, msg.message),
        Err(e) => log::error!("Failed to uninstall component {:?}: {}", id, e),
    }

    version::invalidate_version_cache();
    result
}

/// Reinstall a component by id, dispatching to the appropriate sub-module.
pub async fn reinstall_component(
    id: ComponentId,
    app_handle: Option<&AppHandle>,
) -> Result<ComponentActionResult> {
    let client = common::runtime_client(load_config().ok().as_deref())?;
    let result = match id {
        ComponentId::Python => python::reinstall_component(&client, app_handle).await,
        ComponentId::Nodejs => nodejs::reinstall_nodejs(&client, app_handle).await,
        ComponentId::UV => uv::reinstall_uv(&client, app_handle).await,
    };

    version::invalidate_version_cache();
    result
}

/// Build the PATH environment variable for an instance.
///
/// Order: venv_bin → uv dir → nodejs shim dir → (optional) system PATH
pub fn build_instance_path(venv_python: &Path, ignore_external_path: bool) -> Result<OsString> {
    let venv_bin = venv_python
        .parent()
        .ok_or_else(|| AppError::io("Invalid venv python path"))?;

    let mut paths = vec![venv_bin.to_path_buf()];

    // Make uv/uvx directly invokable by child processes.
    let uv_dir = get_component_dir("uv");
    if uv::is_uv_installed() {
        paths.push(uv_dir);
    }

    // If Node.js component is installed, add the shim directory only.
    // The shims themselves prepend the real node/npm bin dirs internally.
    let nodejs_dir = get_component_dir("nodejs");
    let node_exe = get_node_exe_path(&nodejs_dir);
    if node_exe.exists() {
        paths.push(get_nodejs_shim_dir());
    }

    if !ignore_external_path {
        // Append system PATH (filtering duplicates)
        if let Some(existing) = env::var_os("PATH") {
            let extra: Vec<_> = env::split_paths(&existing)
                .filter(|p| !paths.contains(p))
                .collect();
            paths.extend(extra);
        }
    }

    env::join_paths(paths)
        .map_err(|e| AppError::io(format!("Failed to build instance PATH: {}", e)))
}
