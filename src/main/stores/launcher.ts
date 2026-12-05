import { computed, ref } from "vue";
import type { AppSnapshot, InstanceStatus } from "../types/launcher";
import { getAppSnapshot } from "../services/app";
import { toUserMessage } from "../services/errors";
import { listenInstancesSnapshot } from "../services/events";

const snapshot = ref<AppSnapshot | null>(null);
const loading = ref(false);
const error = ref<string | null>(null);

const instances = computed(() => snapshot.value?.instances ?? []);
const versions = computed(() => snapshot.value?.versions ?? []);
const backups = computed(() => snapshot.value?.backups ?? []);
const components = computed(() => snapshot.value?.components.components ?? []);
const config = computed(() => snapshot.value?.config ?? null);
const proxyPasswordConfigured = computed(
  () => snapshot.value?.proxy_password_configured ?? false,
);
const dataDir = computed(() => snapshot.value?.data_dir ?? "");

let initPromise: Promise<void> | null = null;
let refreshChain: Promise<void> | null = null;
let refreshQueued = false;
let instanceEventVersion = 0;
let latestEventInstances: InstanceStatus[] | null = null;

async function loadOnce(): Promise<void> {
  const requestEventVersion = instanceEventVersion;
  loading.value = true;
  try {
    const next = await getAppSnapshot();
    snapshot.value =
      requestEventVersion !== instanceEventVersion && latestEventInstances
        ? { ...next, instances: latestEventInstances }
        : next;
    error.value = null;
  } catch (cause) {
    error.value = toUserMessage(cause);
  } finally {
    loading.value = false;
  }
}

/**
 * Refreshes the snapshot with a serialized request chain. Requests issued
 * while a refresh is running are coalesced into one follow-up run, so a later
 * result always reflects at least the latest invalidation.
 */
export function refresh(): Promise<void> {
  if (refreshChain) {
    refreshQueued = true;
    return refreshChain;
  }

  refreshChain = (async () => {
    do {
      refreshQueued = false;
      await loadOnce();
    } while (refreshQueued);
  })().finally(() => {
    refreshChain = null;
  });

  return refreshChain;
}

function initLauncherStore(): Promise<void> {
  if (initPromise) {
    return initPromise;
  }

  initPromise = (async () => {
    try {
      await listenInstancesSnapshot((next) => {
        latestEventInstances = next.instances;
        instanceEventVersion += 1;
        if (snapshot.value) {
          snapshot.value = { ...snapshot.value, instances: next.instances };
        }
      });
    } catch (cause) {
      error.value = toUserMessage(cause);
    }
    await refresh();
  })();

  return initPromise;
}

/**
 * Runs a mutating command and refreshes the snapshot afterwards. The real
 * backend only pushes `instances-snapshot` on process lifecycle changes, so
 * create, update, delete, config, version and backup commands need this refresh.
 */
export async function runMutation<T>(task: () => Promise<T>): Promise<T> {
  try {
    const result = await task();
    await refresh();
    return result;
  } catch (cause) {
    void refresh();
    throw cause;
  }
}

export function useLauncherStore() {
  return {
    snapshot,
    instances,
    versions,
    backups,
    components,
    config,
    proxyPasswordConfigured,
    dataDir,
    loading,
    error,
    refresh,
    runMutation,
    init: initLauncherStore,
  };
}
