import { ref } from "vue";

/**
 * Hands an instance backup requested outside the Instances page (from the
 * command palette) over to that page, which owns the confirmation dialog,
 * note field, and lock preflight for it. The palette must not bypass that
 * flow, so it only records the request and navigates.
 */
const pendingBackupInstanceId = ref<string | null>(null);

export function requestInstanceBackup(instanceId: string): void {
  pendingBackupInstanceId.value = instanceId;
}

export function consumeInstanceBackupRequest(): string | null {
  const instanceId = pendingBackupInstanceId.value;
  pendingBackupInstanceId.value = null;
  return instanceId;
}

export function useInstanceActionsStore() {
  return {
    pendingBackupInstanceId,
    requestInstanceBackup,
    consumeInstanceBackupRequest,
  };
}
