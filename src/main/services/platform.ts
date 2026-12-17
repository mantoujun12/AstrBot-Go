import { System } from "@wailsio/runtime";

export type DesktopPlatform = "macos" | "windows" | "linux" | "web";

// The Wails runtime injects window._wails.environment before the page bundle
// runs; System.Is* reads that runtime metadata. The UA fallback covers preview
// or test environments where the injected runtime metadata is absent.
export function detectDesktopPlatform(): DesktopPlatform {
  if (System.IsMac()) return "macos";
  if (System.IsWindows()) return "windows";
  if (System.IsLinux()) return "linux";

  const platformText = `${navigator.userAgent} ${navigator.platform ?? ""}`;
  if (/Macintosh|Mac OS X|MacIntel/i.test(platformText)) return "macos";
  if (/Windows|Win32|Win64/i.test(platformText)) return "windows";
  if (/Linux|X11/i.test(platformText)) return "linux";
  return "web";
}

export function applyDesktopPlatformAttributes(platform: DesktopPlatform): void {
  const root = document.documentElement;
  root.setAttribute("data-platform", platform);
  root.setAttribute("data-astrbot-desktop-platform", platform);
}
