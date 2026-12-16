import {
  CreateBackup,
  CreateHotBackup,
  DeleteBackup,
  RestoreBackup,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/backupservice.js";

export function createBackup(
  instanceId: string,
  note?: string,
): Promise<string> {
  return CreateBackup(instanceId, note ?? null);
}

export function createHotBackup(
  instanceId: string,
  note?: string,
): Promise<string> {
  return CreateHotBackup(instanceId, note ?? null);
}

export function restoreBackup(backupPath: string): Promise<void> {
  return RestoreBackup(backupPath);
}

export function deleteBackup(backupPath: string): Promise<void> {
  return DeleteBackup(backupPath);
}
