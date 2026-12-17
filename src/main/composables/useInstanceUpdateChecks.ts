import { computed, ref, watch } from "vue";
import { toUserMessage } from "../services/errors";
import { checkInstanceUpdates } from "../services/updates";
import { useLauncherStore } from "../stores/launcher";
import type {
  InstanceUpdateCheckResult,
  InstanceUpdateInfo,
} from "../types/launcher";

export function useInstanceUpdateChecks() {
  const { snapshot, instances } = useLauncherStore();
  const updateCheck = ref<InstanceUpdateCheckResult | null>(null);
  const updatesLoading = ref(false);
  const updatesError = ref<string | null>(null);
  let updatesRequest = 0;

  const updatesById = computed(() => {
    const byId = new Map<string, InstanceUpdateInfo>();
    for (const update of updateCheck.value?.instances ?? []) {
      byId.set(update.instance_id, update);
    }
    return byId;
  });

  function updateInfoFor(instanceId: string): InstanceUpdateInfo | null {
    return updatesById.value.get(instanceId) ?? null;
  }

  const latestRelease = computed(
    () => updateCheck.value?.latest_release ?? null,
  );
  const updateAvailableInstances = computed(() =>
    instances.value.filter(
      (instance) => updateInfoFor(instance.id)?.state === "available",
    ),
  );

  async function loadUpdateCheck(forceRefresh = false): Promise<void> {
    const request = ++updatesRequest;
    updatesLoading.value = true;
    updatesError.value = null;
    try {
      const result = await checkInstanceUpdates(forceRefresh);
      if (request === updatesRequest) {
        updateCheck.value = result;
      }
    } catch (cause) {
      if (request === updatesRequest) {
        updateCheck.value = null;
        updatesError.value = toUserMessage(cause);
      }
    } finally {
      if (request === updatesRequest) {
        updatesLoading.value = false;
      }
    }
  }

  function retryUpdateCheck(): void {
    void loadUpdateCheck(true);
  }

  const updateFingerprint = computed(() => {
    const enabled = snapshot.value?.config.check_instance_update ? "1" : "0";
    const instanceState = instances.value
      .map(
        (instance) =>
          `${instance.id}:${instance.version}:${instance.check_update_enabled ? "1" : "0"}`,
      )
      .join("|");
    return `${enabled}|${instanceState}`;
  });

  watch(
    updateFingerprint,
    () => {
      if (snapshot.value !== null) void loadUpdateCheck();
    },
    { immediate: true },
  );

  return {
    updatesLoading,
    updatesError,
    latestRelease,
    updateAvailableInstances,
    updateInfoFor,
    loadUpdateCheck,
    retryUpdateCheck,
  };
}
