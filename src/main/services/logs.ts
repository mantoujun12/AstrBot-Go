import { invoke } from "@tauri-apps/api/core";
import { save } from "@tauri-apps/plugin-dialog";
import { GetInstanceLogs } from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/logservice.js";
import { i18n } from "../i18n";
import type { DiagnosticsSummary, LogEntry } from "../types/launcher";
import { toLogEntry } from "./events";

/** Most recent persisted entries for a source (`system` or an instance id). */
export async function getInstanceLogs(
  source: string,
  tailLines: number,
): Promise<LogEntry[]> {
  const raw = await GetInstanceLogs(source, tailLines);
  if (!Array.isArray(raw)) {
    return [];
  }
  return raw
    .map(toLogEntry)
    .filter((entry): entry is LogEntry => entry !== null);
}

/**
 * Ask for a destination and build the redacted diagnostics bundle there.
 * Returns `false` when the user cancels the save dialog.
 */
export async function exportDiagnosticsBundle(): Promise<boolean> {
  const stamp = new Date().toISOString().slice(0, 19).replace(/[T:]/g, "-");
  const destination = await save({
    defaultPath: `astrbot-diagnostics-${stamp}.zip`,
    filters: [{ name: "ZIP", extensions: ["zip"] }],
    title: i18n.global.t("logs.exportDiagnostics"),
  });
  if (typeof destination !== "string" || destination.trim() === "") {
    return false;
  }
  await invoke<DiagnosticsSummary>("export_diagnostics_bundle", {
    destination,
  });
  return true;
}