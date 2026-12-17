import { Events } from "@wailsio/runtime";
import { isLanguagePreference } from "../i18n/locale";
import type {
  DefaultCredentials,
  DeployProgress,
  DownloadProgress,
  InstanceRestartEvent,
  InstancesSnapshot,
  LogEntry,
  LogLevel,
  PreferencesChangedEvent,
  ReduceMotionPreference,
  ResourceAlertEvent,
  ScheduledJob,
  TaskRecord,
  ThemePreference,
} from "../types/launcher";
import { toScheduledJob } from "./scheduled";
import { toTaskRecord } from "./tasks";
import type { TrayPanelAction } from "./tray";

export type UnlistenFn = () => void;

/**
 * Subscribe to a backend event through the Wails runtime while keeping the
 * existing `{ payload }` handler shape shared with the Tauri implementation.
 */
function listen(
  name: string,
  handler: (event: { payload: unknown }) => void,
): Promise<UnlistenFn> {
  const cancel = Events.On(name as never, (event) => {
    handler({ payload: event.data });
  });
  return Promise.resolve(cancel as UnlistenFn);
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function normalizeLevel(value: unknown): LogLevel {
  if (value === "debug") {
    return "debug";
  }
  if (value === "info") {
    return "info";
  }
  if (value === "warn" || value === "warning") {
    return "warn";
  }
  if (value === "error") {
    return "error";
  }
  // The backend logs through the `log` crate, which may also emit `trace`.
  if (value === "trace") {
    return "debug";
  }
  return "info";
}

function isInstancesSnapshot(value: unknown): value is InstancesSnapshot {
  return isRecord(value) && Array.isArray(value.instances);
}

/** Validate one log entry payload from an invoke result or event. */
export function toLogEntry(value: unknown): LogEntry | null {
  if (!isRecord(value)) {
    return null;
  }
  if (typeof value.source !== "string" || typeof value.message !== "string") {
    return null;
  }
  return {
    source: value.source,
    level: normalizeLevel(value.level),
    message: value.message,
    timestamp: typeof value.timestamp === "string" ? value.timestamp : "",
  };
}

function toDownloadProgress(value: unknown): DownloadProgress | null {
  if (!isRecord(value) || typeof value.id !== "string") {
    return null;
  }
  const downloaded = typeof value.downloaded === "number" ? value.downloaded : 0;
  const total = typeof value.total === "number" ? value.total : null;
  const progress = typeof value.progress === "number" ? value.progress : null;
  const speed = typeof value.speed === "number" ? value.speed : null;
  return {
    id: value.id,
    downloaded,
    total,
    progress,
    speed,
    step: typeof value.step === "string" ? value.step : "",
    message: typeof value.message === "string" ? value.message : "",
  };
}

function toDeployProgress(value: unknown): DeployProgress | null {
  if (
    !isRecord(value) ||
    typeof value.instance_id !== "string" ||
    typeof value.step !== "string"
  ) {
    return null;
  }
  return {
    instance_id: value.instance_id,
    step: value.step,
    message: typeof value.message === "string" ? value.message : "",
    progress: typeof value.progress === "number" ? value.progress : 0,
  };
}

function toDefaultCredentials(value: unknown): DefaultCredentials | null {
  if (
    !isRecord(value) ||
    typeof value.source !== "string" ||
    typeof value.display_name !== "string" ||
    typeof value.username !== "string" ||
    typeof value.password !== "string"
  ) {
    return null;
  }
  return {
    source: value.source,
    display_name: value.display_name,
    username: value.username,
    password: value.password,
  };
}

function toResourceAlert(value: unknown): ResourceAlertEvent | null {
  if (!isRecord(value)) {
    return null;
  }
  const metric = value.metric;
  if (
    typeof value.instance_id !== "string" ||
    (metric !== "cpu" && metric !== "memory" && metric !== "disk") ||
    typeof value.value !== "number" ||
    typeof value.threshold !== "number"
  ) {
    return null;
  }
  return {
    instance_id: value.instance_id,
    metric,
    value: value.value,
    threshold: value.threshold,
  };
}

function toInstanceRestartEvent(value: unknown): InstanceRestartEvent | null {
  if (
    !isRecord(value) ||
    typeof value.instance_id !== "string" ||
    typeof value.instance_name !== "string"
  ) {
    return null;
  }
  const attempt = Number(value.attempt);
  const maxRetries = Number(value.max_retries);
  const delaySecs = Number(value.delay_secs);
  if (
    !Number.isFinite(attempt) ||
    !Number.isFinite(maxRetries) ||
    !Number.isFinite(delaySecs)
  ) {
    return null;
  }
  const recentLogs = Array.isArray(value.recent_logs)
    ? value.recent_logs
        .filter((line): line is string => typeof line === "string")
        .slice(0, 50)
    : [];
  return {
    instance_id: value.instance_id,
    instance_name: value.instance_name,
    attempt,
    max_retries: maxRetries,
    will_retry: value.will_retry === true,
    delay_secs: delaySecs,
    reason: typeof value.reason === "string" ? value.reason : "",
    recent_logs: recentLogs,
  };
}

export function listenInstanceRestart(
  handler: (event: InstanceRestartEvent) => void,
): Promise<UnlistenFn> {
  return listen("instance-restart", (event) => {
    const payload = toInstanceRestartEvent(event.payload);
    if (payload) {
      handler(payload);
    }
  });
}

function isThemePreference(value: unknown): value is ThemePreference {
  return value === "system" || value === "light" || value === "dark";
}

function isReduceMotionPreference(
  value: unknown,
): value is ReduceMotionPreference {
  return value === "system" || value === "on" || value === "off";
}

function toPreferencesChanged(value: unknown): PreferencesChangedEvent | null {
  if (
    !isRecord(value) ||
    !isThemePreference(value.theme_preference) ||
    !isLanguagePreference(value.language_preference) ||
    !isReduceMotionPreference(value.reduce_motion_preference)
  ) {
    return null;
  }
  return {
    theme_preference: value.theme_preference,
    language_preference: value.language_preference,
    reduce_motion_preference: value.reduce_motion_preference,
  };
}

/** Appearance preference saved in any window, broadcast to every window. */
export function listenPreferencesChanged(
  handler: (preferences: PreferencesChangedEvent) => void,
): Promise<UnlistenFn> {
  return listen("preferences-changed", (event) => {
    const preferences = toPreferencesChanged(event.payload);
    if (preferences) {
      handler(preferences);
    }
  });
}

export function listenInstancesSnapshot(
  handler: (snapshot: InstancesSnapshot) => void,
): Promise<UnlistenFn> {
  return listen("instances-snapshot", (event) => {
    if (isInstancesSnapshot(event.payload)) {
      handler(event.payload);
    }
  });
}

export function listenTrayPanelShown(handler: () => void): Promise<UnlistenFn> {
  return listen("tray-panel-shown", () => {
    handler();
  });
}

function toTrayPanelAction(value: unknown): TrayPanelAction | null {
  if (!isRecord(value)) {
    return null;
  }
  if (value.kind === "settings") {
    return { kind: "settings" };
  }
  if (
    value.kind === "instance" &&
    typeof value.instanceId === "string" &&
    value.instanceId !== ""
  ) {
    return { kind: "instance", instanceId: value.instanceId };
  }
  return null;
}

export function listenTrayPanelAction(
  handler: (action: TrayPanelAction) => void,
): Promise<UnlistenFn> {
  return listen("tray-panel-action", (event) => {
    const action = toTrayPanelAction(event.payload);
    if (action) {
      handler(action);
    }
  });
}

export function listenLogEntry(
  handler: (entry: LogEntry) => void,
): Promise<UnlistenFn> {
  return listen("log-entry", (event) => {
    const entry = toLogEntry(event.payload);
    if (entry) {
      handler(entry);
    }
  });
}

export function listenDownloadProgress(
  handler: (progress: DownloadProgress) => void,
): Promise<UnlistenFn> {
  return listen("download-progress", (event) => {
    const progress = toDownloadProgress(event.payload);
    if (progress) {
      handler(progress);
    }
  });
}

export function listenDeployProgress(
  handler: (progress: DeployProgress) => void,
): Promise<UnlistenFn> {
  return listen("deploy-progress", (event) => {
    const progress = toDeployProgress(event.payload);
    if (progress) {
      handler(progress);
    }
  });
}

export function listenTaskUpdated(
  handler: (task: TaskRecord) => void,
): Promise<UnlistenFn> {
  return listen("task-updated", (event) => {
    const task = toTaskRecord(event.payload);
    if (task) {
      handler(task);
    }
  });
}

export function listenTaskRemoved(
  handler: (taskId: string) => void,
): Promise<UnlistenFn> {
  return listen("task-removed", (event) => {
    if (typeof event.payload === "string") {
      handler(event.payload);
    }
  });
}

export function listenScheduledJobsUpdated(
  handler: (jobs: ScheduledJob[]) => void,
): Promise<UnlistenFn> {
  return listen("scheduled-jobs-updated", (event) => {
    if (!Array.isArray(event.payload)) {
      return;
    }
    const jobs = event.payload
      .map(toScheduledJob)
      .filter((job): job is ScheduledJob => job !== null);
    handler(jobs);
  });
}

export function listenDefaultCredentials(
  handler: (credentials: DefaultCredentials) => void,
): Promise<UnlistenFn> {
  return listen("default-credentials-detected", (event) => {
    const credentials = toDefaultCredentials(event.payload);
    if (credentials) {
      handler(credentials);
    }
  });
}

export function listenResourceAlert(
  handler: (alert: ResourceAlertEvent) => void,
): Promise<UnlistenFn> {
  return listen("resource-alert", (event) => {
    const alert = toResourceAlert(event.payload);
    if (alert) {
      handler(alert);
    }
  });
}
