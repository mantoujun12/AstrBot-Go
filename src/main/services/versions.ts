import { FetchReleases } from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/githubservice.js";
import {
  CancelVersionDownload,
  InstallVersion,
  PauseVersionDownload,
  ResumeVersionDownload,
  UninstallVersion,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/versionservice.js";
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
  return InstallVersion(release);
}

export function pauseVersionDownload(version: string): Promise<void> {
  return PauseVersionDownload(version);
}

export function resumeVersionDownload(version: string): Promise<void> {
  return ResumeVersionDownload(version);
}

export function cancelVersionDownload(version: string): Promise<void> {
  return CancelVersionDownload(version);
}

export function uninstallVersion(version: string): Promise<void> {
  return UninstallVersion(version);
}
