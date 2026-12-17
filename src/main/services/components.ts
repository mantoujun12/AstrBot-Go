import {
  ClearUvCache,
  InstallComponent,
  ReinstallComponent,
  UninstallComponent,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/componentservice.js";
import type { ComponentActionResult, ComponentId } from "../types/launcher";

function toActionResult(result: {
  key: string;
  versions: string[] | null;
  message: string;
}): ComponentActionResult {
  return {
    key: result.key,
    versions: result.versions ?? [],
    message: result.message,
  };
}

export function installComponent(
  componentId: ComponentId,
): Promise<ComponentActionResult> {
  return InstallComponent(componentId).then(toActionResult);
}

export function reinstallComponent(
  componentId: ComponentId,
): Promise<ComponentActionResult> {
  return ReinstallComponent(componentId).then(toActionResult);
}

export function uninstallComponent(
  componentId: ComponentId,
): Promise<ComponentActionResult> {
  return UninstallComponent(componentId).then(toActionResult);
}

export function clearUvCache(): Promise<void> {
  return ClearUvCache();
}
