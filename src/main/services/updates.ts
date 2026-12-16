import { invoke } from "@tauri-apps/api/core";
import { CheckComponentUpdates } from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/componentservice.js";
import type {
  ComponentUpdateCheckResult,
  ComponentUpdateState,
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
  return CheckComponentUpdates(forceRefresh).then((result) => ({
    check_enabled: result.check_enabled,
    components: (result.components ?? []).map((item) => ({
      component_id: item.component_id,
      runtime_id: item.runtime_id,
      installed_version: item.installed_version,
      latest_version: item.latest_version,
      state: item.state as ComponentUpdateState,
      error: item.error,
    })),
  }));
}
