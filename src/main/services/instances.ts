import { invoke } from "@tauri-apps/api/core";
import {
  SaveInstanceScanPaths,
  SaveInstanceSourceEnabled,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/configservice.js";
import {
  CheckInstanceHealth,
  ClearInstanceData,
  ClearInstanceVenv,
  ClearPycache,
  CreateInstance,
  DeleteInstance,
  OpenInstanceCoreFolder,
  RebuildInstanceManifest,
  RepairInstance,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/instanceservice.js";
import type {
  LockCheckTarget,
  InstanceHealthReport,
  InstanceHealthGrade,
  InstanceHealthCheckKey,
  InstanceHealthCheckStatus,
  InstanceHealthDetailCode,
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
  return DeleteInstance(instanceId);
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
  return CheckInstanceHealth(instanceId).then((report) => ({
    overall: report.overall as InstanceHealthGrade,
    checks: (report.checks ?? []).map((check) => ({
      key: check.key as InstanceHealthCheckKey,
      status: check.status as InstanceHealthCheckStatus,
      detail_code: check.detail_code as InstanceHealthDetailCode,
      value: check.value,
    })),
  }));
}

export function openInstanceCoreFolder(instanceId: string): Promise<void> {
  return OpenInstanceCoreFolder(instanceId);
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
  return ClearInstanceData(instanceId);
}

export function clearInstanceVenv(instanceId: string): Promise<void> {
  return ClearInstanceVenv(instanceId);
}

export function clearPycache(instanceId: string): Promise<void> {
  return ClearPycache(instanceId);
}

export function repairInstance(
  instanceId: string,
  preserveScope: RepairPreserveScope,
): Promise<void> {
  return RepairInstance(instanceId, preserveScope);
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
