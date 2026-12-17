import { CheckComponentUpdates } from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/componentservice.js";
import { CheckInstanceUpdates } from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/versionservice.js";
import type {
  ComponentUpdateCheckResult,
  ComponentUpdateState,
  InstanceUpdateCheckResult,
} from "../types/launcher";

export async function checkInstanceUpdates(
  forceRefresh = false,
): Promise<InstanceUpdateCheckResult> {
  const result = await CheckInstanceUpdates(forceRefresh);
  return {
    update_check_enabled: result.update_check_enabled,
    latest_release: result.latest_release
      ? { ...result.latest_release, assets: result.latest_release.assets ?? [] }
      : null,
    instances: (result.instances ?? []).map((item) => ({
      instance_id: item.instance_id,
      current_version: item.current_version,
      latest_version: item.latest_version,
      state: item.state as InstanceUpdateCheckResult["instances"][number]["state"],
      check_enabled: item.check_enabled,
    })),
  };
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
