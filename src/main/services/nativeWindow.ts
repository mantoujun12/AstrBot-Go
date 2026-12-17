import { SetWindowTheme } from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/windowservice.js";

export async function syncWindowTheme(isDark: boolean): Promise<void> {
  try {
    await SetWindowTheme(isDark);
  } catch {
    // Native theme sync is cosmetic; the webview theme still applies.
    console.debug("Native window theme sync failed; skipped.");
  }
}
