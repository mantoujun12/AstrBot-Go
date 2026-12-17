<script setup lang="ts">
import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";
import { useRouter } from "vue-router";
import { useOperation } from "../composables/useOperation";
import { openChatWindow } from "../services/chat";
import {
  restartInstance,
  startInstance,
  stopInstance,
} from "../services/instances";
import { useCommandPaletteStore } from "../stores/commandPalette";
import { useInstanceActionsStore } from "../stores/instanceActions";
import { useLauncherStore } from "../stores/launcher";
import { showErrorToast, showToast } from "../stores/toast";
import { useTabsStore } from "../stores/tabs";
import {
  buildCommandPaletteEntries,
  filterCommandPaletteEntries,
  groupCommandPaletteEntries,
  type CommandPaletteAction,
} from "../utils/commandPalette";
import {
  instanceOperationKey,
  instanceOperationKeys,
} from "../utils/instanceOperations";

/**
 * Labs `VCommandPalette` item shapes (the package exports no item types, and
 * the experimental API is verified against the installed 4.3.4 source):
 * action items run `onClick` and close the dialog, subheaders group them.
 */
type PaletteItem =
  | { type: "subheader"; title: string }
  | {
      type: "item";
      title: string;
      subtitle?: string;
      prependIcon?: string;
      value: string;
      onClick: () => void;
    };

const { t } = useI18n();
const router = useRouter();
const { instances } = useLauncherStore();
const { open, enabled } = useCommandPaletteStore();
const { requestInstanceBackup } = useInstanceActionsStore();
const { activateHome, openInstanceTab } = useTabsStore();
const { isBusy, run } = useOperation();

const search = ref("");

// Filtering happens here (not via the palette's built-in filter) so group
// headers only appear for groups with matches and keywords can participate.
const entries = computed(() =>
  filterCommandPaletteEntries(
    buildCommandPaletteEntries(
      { enabled: enabled.value, instances: instances.value },
      t,
    ),
    search.value,
  ),
);

const items = computed<PaletteItem[]>(() => {
  const result: PaletteItem[] = [];
  for (const group of groupCommandPaletteEntries(entries.value)) {
    result.push({ type: "subheader", title: t(group.labelKey) });
    for (const entry of group.entries) {
      result.push({
        type: "item",
        title: entry.title,
        subtitle: entry.subtitle === "" ? undefined : entry.subtitle,
        prependIcon: entry.icon,
        value: entry.id,
        onClick: () => execute(entry.action),
      });
    }
  }
  return result;
});

async function runInstanceOperation(
  instanceId: string,
  kind: "start" | "stop" | "restart",
): Promise<void> {
  const instance = instances.value.find((entry) => entry.id === instanceId);
  if (!instance) {
    return;
  }
  // The palette cannot disable items, so a busy instance reports the same
  // toast the page's lockable actions use instead of failing silently.
  if (instanceOperationKeys(instanceId).some((key) => isBusy(key))) {
    showToast(t("instances.toasts.busy"), "info");
    return;
  }
  const task: () => Promise<unknown> =
    kind === "start"
      ? () => startInstance(instanceId)
      : kind === "stop"
        ? () => stopInstance(instanceId)
        : () => restartInstance(instanceId);
  await run(instanceOperationKey(instanceId, kind), task, {
    success:
      kind === "stop"
        ? t("instances.toasts.stopped")
        : t("instances.toasts.started", { name: instance.name }),
  });
}

function execute(action: CommandPaletteAction): void {
  switch (action.kind) {
    case "navigate":
      // Route changes only show on the home pane, so leave any active
      // instance tab first (the sidebar's navigate handler does the same).
      activateHome();
      void router.push(action.to);
      return;
    case "openChatWindow":
      openChatWindow().catch((cause: unknown) => {
        showErrorToast(cause);
      });
      return;
    case "openInstanceTab":
      openInstanceTab(action.instanceId);
      return;
    case "startInstance":
    case "stopInstance":
    case "restartInstance":
      void runInstanceOperation(
        action.instanceId,
        action.kind === "startInstance"
          ? "start"
          : action.kind === "stopInstance"
            ? "stop"
            : "restart",
      );
      return;
    case "backupInstance":
      // The Instances page owns the backup confirmation dialog and lock
      // preflight; hand the request over and land on that page.
      requestInstanceBackup(action.instanceId);
      activateHome();
      void router.push("/instances");
      return;
  }
}
</script>

<template>
  <v-command-palette
    v-model="open"
    v-model:search="search"
    :items="items"
    :no-filter="true"
    :placeholder="t('commandPalette.placeholder')"
    :no-data-text="t('commandPalette.empty')"
    density="compact"
    :list-props="{ density: 'compact' }"
  />
</template>
