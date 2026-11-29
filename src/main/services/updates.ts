import { invoke } from "@tauri-apps/api/core";
import type {
  ComponentUpdateCheckResult,
  InstanceUpdateCheckResult,
} from "../types/launcher";

export function checkInstanceUpdates(
  forceRefresh = false,
): Promise<InstanceUpdateCheckResult> {
  return invoke<InstanceUpdateCheckResult>("check_instance_updates", {
    forceRefresh,
  });
}

export function checkComponentUpdates(
  forceRefresh = false,
): Promise<ComponentUpdateCheckResult> {
  return invoke<ComponentUpdateCheckResult>("check_component_updates", {
    forceRefresh,
  });
}
