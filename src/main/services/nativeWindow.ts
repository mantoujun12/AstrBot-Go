import { System } from "@wailsio/runtime";
import { WindowEffect as NativeWindowEffect } from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/models.js";
import {
  AvailableWindowEffects,
  SetWindowEffect,
  SetWindowTheme,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/windowservice.js";

export async function syncWindowTheme(isDark: boolean): Promise<void> {
  try {
    await SetWindowTheme(isDark);
  } catch {
    // Native theme sync is cosmetic; the webview theme still applies.
    console.debug("Native window theme sync failed; skipped.");
  }
}

const nativeEffects = {
  solid: NativeWindowEffect.WindowEffectSolid,
  mica: NativeWindowEffect.WindowEffectMica,
  micaAlt: NativeWindowEffect.WindowEffectMicaAlt,
  acrylic: NativeWindowEffect.WindowEffectAcrylic,
  vibrancy: NativeWindowEffect.WindowEffectVibrancy,
};

export type WindowEffect = keyof typeof nativeEffects;

export function isWindowEffect(value: unknown): value is WindowEffect {
  return typeof value === "string" && Object.prototype.hasOwnProperty.call(nativeEffects, value);
}

export async function availableWindowEffects(): Promise<WindowEffect[]> {
  // A browser can have the same user agent as a desktop webview, but it
  // cannot apply a material to a native window.
  if (!System.IsWindows() && !System.IsMac()) return ["solid"];
  const values: unknown[] = (await AvailableWindowEffects()) ?? [];
  return ["solid", ...values.filter(isWindowEffect).filter((value) => value !== "solid")];
}

export async function setWindowEffect(effect: WindowEffect): Promise<void> {
  await SetWindowEffect(nativeEffects[effect]);
}
