import { invoke } from "@tauri-apps/api/core";
import { FetchReleases } from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/githubservice.js";
import type { GitHubRelease } from "../types/launcher";

export function fetchReleases(forceRefresh = false): Promise<GitHubRelease[]> {
  return FetchReleases(forceRefresh).then((releases) =>
    (releases ?? []).map((release) => ({
      ...release,
      assets: release.assets ?? [],
    })),
  );
}

export function installVersion(release: GitHubRelease): Promise<void> {
  return invoke("install_version", { release });
}

export function pauseVersionDownload(version: string): Promise<void> {
  return invoke("pause_download", { id: version });
}

export function resumeVersionDownload(version: string): Promise<void> {
  return invoke("resume_download", { id: version });
}

export function cancelVersionDownload(version: string): Promise<void> {
  return invoke("cancel_download", { id: version });
}

export function uninstallVersion(version: string): Promise<void> {
  return invoke("uninstall_version", { version });
}
