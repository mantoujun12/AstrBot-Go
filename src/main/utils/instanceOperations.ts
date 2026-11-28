/**
 * Busy-key contract for per-instance operations run through `useOperation`.
 * Shared by the Instances page and the command palette so an operation
 * started from one surface blocks the same instance's operations everywhere.
 */
export type InstanceOperationKind =
  | "start"
  | "stop"
  | "restart"
  | "upgrade"
  | "backup"
  | "delete"
  | "clear-data"
  | "clear-venv"
  | "clear-pycache"
  | "repair"
  | "edit";

const INSTANCE_OPERATION_KINDS: readonly InstanceOperationKind[] = [
  "start",
  "stop",
  "restart",
  "upgrade",
  "backup",
  "delete",
  "clear-data",
  "clear-venv",
  "clear-pycache",
  "repair",
  "edit",
];

export function instanceOperationKey(
  instanceId: string,
  kind: InstanceOperationKind,
): string {
  return `instance:${instanceId}:${kind}`;
}

export function instanceOperationKeys(instanceId: string): string[] {
  return INSTANCE_OPERATION_KINDS.map((kind) =>
    instanceOperationKey(instanceId, kind),
  );
}
