import { Window } from "@wailsio/runtime";
import {
  NotifyMainWindowReady,
  ShowMainWindow,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/windowservice.js";

export function minimizeWindow(): Promise<void> {
  return Window.Minimise();
}

export function toggleMaximizeWindow(): Promise<void> {
  return Window.ToggleMaximise();
}

export function closeWindow(): Promise<void> {
  return Window.Close();
}

export function showMainWindow(): Promise<void> {
  return ShowMainWindow();
}

export function notifyMainWindowReady(): Promise<void> {
  return NotifyMainWindowReady();
}

export function isWindowMaximized(): Promise<boolean> {
  return Window.IsMaximised();
}

export function setWindowTitle(title: string): Promise<void> {
  return Window.SetTitle(title);
}

export function onWindowResize(handler: () => void): Promise<() => void> {
  const listener = () => handler();
  window.addEventListener("resize", listener);
  return Promise.resolve(() => window.removeEventListener("resize", listener));
}
