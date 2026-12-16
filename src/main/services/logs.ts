import { Dialogs } from "@wailsio/runtime";
import {
  ExportDiagnosticsBundle,
  GetInstanceLogs,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/logservice.js";
import { i18n } from "../i18n";
import type { LogEntry } from "../types/launcher";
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
  const destination = await Dialogs.SaveFile({
    Filename: `astrbot-diagnostics-${stamp}.zip`,
    Filters: [{ DisplayName: "ZIP", Pattern: "*.zip" }],
    Title: i18n.global.t("logs.exportDiagnostics"),
  });
  if (typeof destination !== "string" || destination.trim() === "") {
    return false;
  }
  await ExportDiagnosticsBundle(destination);
  return true;
}