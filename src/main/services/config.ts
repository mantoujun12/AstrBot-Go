import { invoke } from "@tauri-apps/api/core";
import type {
  LanguagePreference,
  ReduceMotionPreference,
  ThemePreference,
} from "../types/launcher";
import {
  IsLinux,
  SaveAllowLocalDnsProbe,
  SaveAutoCheckLauncherUpdate,
  SaveAutoUpdateLauncher,
  SaveAutostartMinimizeToTray,
  SaveCheckComponentUpdate,
  SaveCheckInstanceUpdate,
  SaveCloseToTray,
  SaveCommandPaletteEnabled,
  SaveIgnoreExternalPath,
  SaveIgnoredLauncherVersion,
  SaveLockCheckExtensionWhitelist,
  SaveNodejsMirror,
  SaveNotificationAlertsEnabled,
  SaveNotificationCompletionsEnabled,
  SaveNotificationsEnabled,
  SaveNpmRegistry,
  SavePersistInstanceState,
  SavePythonMirror,
  SaveReduceMotionPreference,
  SaveThemePreference,
  SaveUseShortInstanceId,
  SaveUvMirror,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/configservice.js";
import {
  ReduceMotionPreference as BackendReduceMotionPreference,
  ThemePreference as BackendThemePreference,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/config/models.js";

// The backend prefers binding enums, while the domain keeps string unions,
// so preference arguments cross the one boundary that is allowed to adapt
// them.

export interface ProxySettings {
  proxyUrl: string;
  proxyPort: string;
  proxyUsername: string;
  proxyPassword: string;
  clearProxyPassword?: boolean;
}

export function saveGitHubProxy(githubProxy: string): Promise<void> {
  return invoke("save_github_proxy", { githubProxy });
}

export function saveProxy(input: ProxySettings): Promise<void> {
  return invoke("save_proxy", {
    proxyUrl: input.proxyUrl,
    proxyPort: input.proxyPort,
    proxyUsername: input.proxyUsername,
    proxyPassword: input.proxyPassword,
    clearProxyPassword: input.clearProxyPassword ?? false,
  });
}

export function savePypiMirror(pypiMirror: string): Promise<void> {
  return invoke("save_pypi_mirror", { pypiMirror });
}

export function saveUseUvForDeps(useUvForDeps: boolean): Promise<void> {
  return invoke("save_use_uv_for_deps", { useUvForDeps });
}

export function saveLanguagePreference(
  languagePreference: LanguagePreference,
): Promise<void> {
  return invoke("save_language_preference", { languagePreference });
}

export function saveNodejsMirror(nodejsMirror: string): Promise<void> {
  return SaveNodejsMirror(nodejsMirror);
}

export function saveNpmRegistry(npmRegistry: string): Promise<void> {
  return SaveNpmRegistry(npmRegistry);
}

export function saveCloseToTray(closeToTray: boolean): Promise<void> {
  return SaveCloseToTray(closeToTray);
}

export function saveAutostartMinimizeToTray(
  autostartMinimizeToTray: boolean,
): Promise<void> {
  return SaveAutostartMinimizeToTray(autostartMinimizeToTray);
}

export function saveCheckInstanceUpdate(
  checkInstanceUpdate: boolean,
): Promise<void> {
  return SaveCheckInstanceUpdate(checkInstanceUpdate);
}

export function saveCheckComponentUpdate(
  checkComponentUpdate: boolean,
): Promise<void> {
  return SaveCheckComponentUpdate(checkComponentUpdate);
}

export function saveAutoCheckLauncherUpdate(
  autoCheckLauncherUpdate: boolean,
): Promise<void> {
  return SaveAutoCheckLauncherUpdate(autoCheckLauncherUpdate);
}

export function saveAutoUpdateLauncher(
  autoUpdateLauncher: boolean,
): Promise<void> {
  return SaveAutoUpdateLauncher(autoUpdateLauncher);
}

export function savePersistInstanceState(
  persistInstanceState: boolean,
): Promise<void> {
  return SavePersistInstanceState(persistInstanceState);
}

export function saveNotificationsEnabled(
  notificationsEnabled: boolean,
): Promise<void> {
  return SaveNotificationsEnabled(notificationsEnabled);
}

export function saveNotificationAlertsEnabled(
  notificationAlertsEnabled: boolean,
): Promise<void> {
  return SaveNotificationAlertsEnabled(notificationAlertsEnabled);
}

export function saveNotificationCompletionsEnabled(
  notificationCompletionsEnabled: boolean,
): Promise<void> {
  return SaveNotificationCompletionsEnabled(notificationCompletionsEnabled);
}

export function saveIgnoreExternalPath(ignoreExternalPath: boolean): Promise<void> {
  return SaveIgnoreExternalPath(ignoreExternalPath);
}

export function saveUseShortInstanceId(useShortInstanceId: boolean): Promise<void> {
  return SaveUseShortInstanceId(useShortInstanceId);
}

export function saveLockCheckExtensionWhitelist(
  lockCheckExtensionWhitelist: boolean,
): Promise<void> {
  return SaveLockCheckExtensionWhitelist(lockCheckExtensionWhitelist);
}

export function saveCommandPaletteEnabled(
  commandPaletteEnabled: boolean,
): Promise<void> {
  return SaveCommandPaletteEnabled(commandPaletteEnabled);
}

export function saveIgnoredLauncherVersion(
  ignoredLauncherVersion: string,
): Promise<void> {
  return SaveIgnoredLauncherVersion(ignoredLauncherVersion);
}

export function saveThemePreference(
  themePreference: ThemePreference,
): Promise<void> {
  return SaveThemePreference(themePreference as BackendThemePreference);
}

export function saveReduceMotionPreference(
  reduceMotionPreference: ReduceMotionPreference,
): Promise<void> {
  return SaveReduceMotionPreference(
    reduceMotionPreference as BackendReduceMotionPreference,
  );
}

export function savePythonMirror(pythonMirror: string): Promise<void> {
  return SavePythonMirror(pythonMirror);
}

export function saveAllowLocalDnsProbe(
  allowLocalDnsProbe: boolean,
): Promise<void> {
  return SaveAllowLocalDnsProbe(allowLocalDnsProbe);
}

export function saveUvMirror(uvMirror: string): Promise<void> {
  return SaveUvMirror(uvMirror);
}

export function isLinux(): Promise<boolean> {
  return IsLinux();
}
