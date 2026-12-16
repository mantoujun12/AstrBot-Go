import { invoke } from "@tauri-apps/api/core";
import {
  SaveInstanceScanPaths,
  SaveInstanceSourceEnabled,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/configservice.js";
import {
  CreateInstance,
  RebuildInstanceManifest,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/instanceservice.js";
import type {
  LockCheckTarget,
  InstanceHealthReport,
  DiscoveredInstancesSnapshot,
  RebuildInstanceManifestResult,
  RepairPreserveScope,
  UpdateInstanceRequest,
  WebuiSession,
} from "../types/launcher";

export interface LockCheckInput {
  target: LockCheckTarget;
  instanceId?: string;
  backupPath?: string;
}

export function createInstance(
  name: string,
  version: string,
  port: number,
): Promise<void> {
  return CreateInstance(name, version, port);
}

export function updateInstance(
  instanceId: string,
  request: UpdateInstanceRequest,
): Promise<void> {
  return invoke("update_instance", { instanceId, request });
}

export function deleteInstance(instanceId: string): Promise<void> {
  return invoke("delete_instance", { instanceId });
}

export function startInstance(instanceId: string): Promise<number> {
  return invoke<number>("start_instance", { instanceId });
}

export function getWebuiSession(instanceId: string): Promise<WebuiSession> {
  return invoke<WebuiSession>("get_webui_session", { instanceId });
}

export function stopInstance(instanceId: string): Promise<void> {
  return invoke("stop_instance", { instanceId });
}

export function restartInstance(instanceId: string): Promise<number> {
  return invoke<number>("restart_instance", { instanceId });
}

export function checkInstanceHealth(
  instanceId: string,
): Promise<InstanceHealthReport> {
  return invoke<InstanceHealthReport>("check_instance_health", { instanceId });
}

export function openInstanceCoreFolder(instanceId: string): Promise<void> {
  return invoke("open_instance_core_folder", { instanceId });
}

export function checkLock(input: LockCheckInput): Promise<void> {
  const args: Record<string, string> = { target: input.target };
  if (input.instanceId !== undefined) {
    args.instanceId = input.instanceId;
  }
  if (input.backupPath !== undefined) {
    args.backupPath = input.backupPath;
  }
  return invoke("check_lock", args);
}

export function clearInstanceData(instanceId: string): Promise<void> {
  return invoke("clear_instance_data", { instanceId });
}

export function clearInstanceVenv(instanceId: string): Promise<void> {
  return invoke("clear_instance_venv", { instanceId });
}

export function clearPycache(instanceId: string): Promise<void> {
  return invoke("clear_pycache", { instanceId });
}

export function repairInstance(
  instanceId: string,
  preserveScope: RepairPreserveScope,
): Promise<void> {
  return invoke("repair_instance", { instanceId, preserveScope });
}

export function rebuildInstanceManifest(): Promise<RebuildInstanceManifestResult> {
  return RebuildInstanceManifest();
}

export function discoverInstances(): Promise<DiscoveredInstancesSnapshot> {
  return invoke<DiscoveredInstancesSnapshot>("list_discovered_instances");
}

export function saveInstanceSourceEnabled(
  source: string,
  enabled: boolean,
): Promise<void> {
  return SaveInstanceSourceEnabled(source, enabled);
}

export function saveInstanceScanPaths(paths: string[]): Promise<string[]> {
  return SaveInstanceScanPaths(paths).then((saved) => saved ?? []);
}
