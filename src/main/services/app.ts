import { Browser, Dialogs } from "@wailsio/runtime";
import { GetAppSnapshot, GetAppVersion } from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/appservice.js";
import {
  OpenFolder,
  SetDataDir,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/datadirservice.js";
import { i18n } from "../i18n";
import type {
  AppConfig,
  AppSnapshot,
  DataDirChangeResult,
  InstanceState,
  LanguagePreference,
  ReduceMotionPreference,
  ThemePreference,
  TrayStyle,
} from "../types/launcher";
import { isHttpUrl } from "../utils/network";

export async function getAppSnapshot(): Promise<AppSnapshot> {
  const snapshot = await GetAppSnapshot();
  const sourceMap = snapshot.config.instance_source_enabled ?? {};
  const instanceSourceEnabled: Record<string, boolean> = {};
  for (const [key, enabled] of Object.entries(sourceMap)) {
    if (typeof enabled === "boolean") {
      instanceSourceEnabled[key] = enabled;
    }
  }
  const config = {
    ...snapshot.config,
    tray_style: snapshot.config.tray_style as TrayStyle,
    theme_preference: snapshot.config.theme_preference as ThemePreference,
    language_preference: snapshot.config.language_preference as LanguagePreference,
    reduce_motion_preference:
      snapshot.config.reduce_motion_preference as ReduceMotionPreference,
    instance_source_enabled: instanceSourceEnabled,
    instance_scan_paths: snapshot.config.instance_scan_paths ?? [],
  } as AppConfig;
  return {
    instances: (snapshot.instances ?? []).map((instance) => ({
      ...instance,
      state: instance.state as InstanceState,
    })),
    versions: snapshot.versions ?? [],
    backups: snapshot.backups ?? [],
    components: {
      components: (snapshot.components.components ?? []).map((status) => ({
        ...status,
        runtimes: status.runtimes ?? [],
      })),
    },
    config,
    proxy_password_configured: snapshot.proxy_password_configured,
    data_dir: snapshot.data_dir,
  };
}

export function openFolder(path: string): Promise<void> {
  return OpenFolder(path);
}

export async function openExternalUrl(url: string): Promise<void> {
  if (!isHttpUrl(url)) {
    throw new Error(i18n.global.t("errors.unsupportedExternalUrl"));
  }
  return Browser.OpenURL(url);
}

export function setDataDir(newDir: string): Promise<DataDirChangeResult> {
  return SetDataDir(newDir);
}

export function getAppVersion(): Promise<string> {
  return GetAppVersion();
}

export async function pickDirectory(): Promise<string | null> {
  const selected = await Dialogs.OpenFile({
    CanChooseDirectories: true,
    CanChooseFiles: false,
    AllowsMultipleSelection: false,
    Title: i18n.global.t("dialogs.pickDirectoryTitle"),
  });

  if (typeof selected === "string" && selected.trim() !== "") {
    return selected;
  }
  return null;
}

/** Pick one skill ZIP; the file name becomes the root-mode skill name hint. */
export async function pickSkillZip(): Promise<{
  path: string;
  nameHint: string;
} | null> {
  const selected = await Dialogs.OpenFile({
    AllowsMultipleSelection: false,
    Filters: [{ DisplayName: "ZIP", Pattern: "*.zip" }],
  });
  if (typeof selected !== "string" || selected.trim() === "") {
    return null;
  }
  const fileName = selected.split(/[\\/]/).pop() ?? "";
  const nameHint = fileName.replace(/\.zip$/i, "");
  return { path: selected, nameHint };
}
