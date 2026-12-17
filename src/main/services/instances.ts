import { GetWebuiSession } from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/chatservice.js";
import {
  SaveInstanceScanPaths,
  SaveInstanceSourceEnabled,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/configservice.js";
import {
  CheckInstanceHealth,
  CheckLock,
  ClearInstanceData,
  ClearInstanceVenv,
  ClearPycache,
  CreateInstance,
  DeleteInstance,
  GetWebuiProxyUrl,
  OpenInstanceCoreFolder,
  RebuildInstanceManifest,
  RepairInstance,
  RestartInstance,
  StartInstance,
  StopInstance,
  UpdateInstance,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/instanceservice.js";
import { ListDiscoveredInstances } from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/versionservice.js";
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
  return UpdateInstance(instanceId, request);
}

export function deleteInstance(instanceId: string): Promise<void> {
  return DeleteInstance(instanceId);
}

export function startInstance(instanceId: string): Promise<number> {
  return StartInstance(instanceId);
}

export async function getWebuiSession(
  instanceId: string,
): Promise<WebuiSession> {
  const session = await GetWebuiSession(instanceId);
  return {
    token: session.token,
    username: session.username,
    source: session.source as WebuiSession["source"],
  };
}

export function stopInstance(instanceId: string): Promise<void> {
  return StopInstance(instanceId);
}

export function restartInstance(instanceId: string): Promise<number> {
  return RestartInstance(instanceId);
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
  return CheckLock(
    input.target,
    input.instanceId ?? null,
    input.backupPath ?? null,
  );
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

export async function discoverInstances(): Promise<DiscoveredInstancesSnapshot> {
  const snapshot = await ListDiscoveredInstances();
  return {
    sources: snapshot.sources ?? [],
    instances: (snapshot.instances ?? []).map((item) => ({
      source: item.source,
      id: item.id,
      name: item.name,
      webui_url: item.webui_url,
      state: item.state as DiscoveredInstancesSnapshot["instances"][number]["state"],
      capabilities: item.capabilities ?? { read_only: true },
      detail: item.detail
        ? {
            kind: item.detail.kind,
            host: item.detail.host ?? "",
            port: item.detail.port ?? 0,
            version: item.detail.version ?? "",
            path: item.detail.path ?? "",
          } as DiscoveredInstancesSnapshot["instances"][number]["detail"]
        : null,
    })),
  };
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

export function getWebuiProxyUrl(instanceId: string): Promise<string> {
	return GetWebuiProxyUrl(instanceId);
}
