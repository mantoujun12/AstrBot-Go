<script setup lang="ts">
import PageRow from "../components/ui/PageRow.vue";
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import EmptyState from "../components/common/EmptyState.vue";
import TaskProgressDialog from "../components/common/TaskProgressDialog.vue";
import { useOperation } from "../composables/useOperation";
import { translateDynamicKey } from "../i18n/dynamic";
import { openExternalUrl } from "../services/app";
import { isWebuiManualLoginRequired } from "../services/errors";
import {
  getWebuiProxyUrl,
  getWebuiSession,
  openInstanceCoreFolder,
  restartInstance,
  startInstance,
  stopInstance,
} from "../services/instances";
import { useLauncherStore } from "../stores/launcher";
import { useProgressStore } from "../stores/progress";
import { useTabsStore } from "../stores/tabs";
import { useTaskStore } from "../stores/tasks";
import { showErrorToast } from "../stores/toast";
import type { InstanceStatus, TaskKind, TaskStatus } from "../types/launcher";
import {
  instanceWebuiSessionOrigin,
  instanceWebuiUrl,
} from "../utils/instanceWebui";
import {
  registerEmbeddedWebuiFrame,
  unregisterEmbeddedWebuiFrame,
} from "../utils/webuiFrameRegistry";

type FrameState = "idle" | "loading" | "ready" | "error";

const props = defineProps<{
  instanceId: string;
}>();

const { t } = useI18n();
const { instances } = useLauncherStore();
const { isBusy, run } = useOperation();
const { activeTab } = useTabsStore();
const { deploys, activeDeployId } = useProgressStore();

const instance = computed<InstanceStatus | null>(
  () => instances.value.find((item) => item.id === props.instanceId) ?? null,
);

const { tasks, init: initTasks } = useTaskStore();

const ACTIVE_TASK_STATUSES: ReadonlySet<TaskStatus> = new Set([
  "queued",
  "running",
  "paused",
  "cancelling",
]);

// Instance-scoped task kinds, mirroring the backend's instance progress
// routing (`Repair | Deploy`): downloads target release tags and backups are
// not instance lifecycle status.
const INSTANCE_TASK_KINDS: ReadonlySet<TaskKind> = new Set([
  "deploy",
  "repair",
]);

// The instance's most recent still-running task center entry, mirroring what
// the Tasks view shows for this target.
const activeInstanceTask = computed(() =>
  tasks.value.find(
    (task) =>
      task.target_id === props.instanceId &&
      INSTANCE_TASK_KINDS.has(task.kind) &&
      ACTIVE_TASK_STATUSES.has(task.status),
  ) ?? null,
);

// Central status text: the active task's live step message — the same
// messages the Tasks view shows — once real steps start flowing; before
// that, the plain lifecycle labels apply. `tasks.status.running` is the
// initial placeholder every instance task registers with, not a step.
const lifecycleStatusText = computed(() => {
  const task = activeInstanceTask.value;
  if (
    task !== null &&
    (task.message_key !== "" || task.message !== "") &&
    task.message_key !== "tasks.status.running"
  ) {
    const translated = task.message_key === "" ? "" : t(task.message_key);
    const message = (
      translated === task.message_key ? task.message : translated
    ).trim();
    if (message !== "") {
      return message;
    }
  }
  return instance.value?.state === "starting"
    ? t("instances.webui.starting")
    : t("instances.webui.stopping");
});

const startKey = computed(() => `instance:${props.instanceId}:start`);
const stopKey = computed(() => `instance:${props.instanceId}:stop`);
const restartKey = computed(() => `instance:${props.instanceId}:restart`);
const startBusy = computed(() => isBusy(startKey.value));
const stopBusy = computed(() => isBusy(stopKey.value));
const restartBusy = computed(() => isBusy(restartKey.value));
const lifecycleBusy = computed(
  () => startBusy.value || stopBusy.value || restartBusy.value,
);

const proxyUrl = ref("");
const directWebuiUrl = computed(() =>
  instance.value ? instanceWebuiUrl(instance.value) : "",
);
const webuiUrl = computed(() => proxyUrl.value || directWebuiUrl.value);

const showIframe = computed(
  () =>
    instance.value !== null &&
    instance.value.state === "running" &&
    instance.value.dashboard_enabled,
);

const frameState = ref<FrameState>("idle");
const frameKey = ref(0);
let loadTimer: ReturnType<typeof setTimeout> | null = null;

function clearLoadTimer(): void {
  if (loadTimer !== null) {
    clearTimeout(loadTimer);
    loadTimer = null;
  }
}

function startFrameLoad(): void {
  clearLoadTimer();
  frameState.value = "loading";
  loadTimer = setTimeout(() => {
    loadTimer = null;
    if (frameState.value === "loading") {
      frameState.value = "error";
    }
  }, 12000);
}

function handleFrameLoad(): void {
  clearLoadTimer();
  frameState.value = "ready";
  void injectWebuiSession();
}

const iframeRef = ref<HTMLIFrameElement | null>(null);
const sessionToastShown = ref(false);

// Passwordless sign-in for the embedded WebUI: the backend exchanges the
// desktop session secret (or the stored panel credentials) for a dashboard JWT, and
// the frame-side initialization script applies it to the SPA storage.
async function injectWebuiSession(): Promise<void> {
  const target = instance.value;
  const frame = iframeRef.value;
  if (!target || !frame || !showIframe.value) {
    return;
  }
  try {
    const proxyOrigin = proxyUrl.value ? new URL(proxyUrl.value).origin : null;
    const frameOrigin = proxyOrigin ?? instanceWebuiSessionOrigin(target);
    if (frameOrigin === null) {
      return;
    }
    const frameUrl = webuiUrl.value;
    const session = await getWebuiSession(target.id);
    if (
      iframeRef.value !== frame ||
      !showIframe.value ||
      instance.value?.id !== target.id ||
      webuiUrl.value !== frameUrl
    ) {
      return;
    }
    frame.contentWindow?.postMessage(
      {
        type: "astrbot-go-webui-session",
        token: session.token,
        username: session.username,
      },
      frameOrigin,
    );
  } catch (cause) {
    // Expected on instances without stored credentials: the WebUI keeps
    // its own sign-in form, so stay silent.
    if (isWebuiManualLoginRequired(cause)) {
      return;
    }
    // Actionable failures (for example a rejected panel login) surface once
    // per view session, not on every iframe reload.
    if (!sessionToastShown.value) {
      sessionToastShown.value = true;
      showErrorToast(cause);
    }
  }
}

function reloadFrame(): void {
  frameKey.value += 1;
  startFrameLoad();
}

const activeDeploy = computed(() =>
  activeDeployId.value === props.instanceId
    ? deploys.value[props.instanceId] ?? null
    : null,
);

const deployDialogOpen = computed(
  () =>
    activeTab.value === props.instanceId &&
    activeDeployId.value === props.instanceId,
);

const maintenanceActive = computed(
  () => activeDeployId.value === props.instanceId,
);

async function startFromEmpty(): Promise<void> {
  const target = instance.value;
  if (!target || isBusy(startKey.value) || maintenanceActive.value) {
    return;
  }

  await run(startKey.value, () => startInstance(target.id), {
    success: t("instances.toasts.started", { name: target.name }),
  });
}

async function stopFromToolbar(): Promise<void> {
  const target = instance.value;
  if (!target || lifecycleBusy.value) {
    return;
  }

  await run(stopKey.value, () => stopInstance(target.id), {
    success: t("instances.toasts.stopped"),
  });
}

async function restartFromToolbar(): Promise<void> {
  const target = instance.value;
  if (!target || lifecycleBusy.value) {
    return;
  }

  await run(restartKey.value, () => restartInstance(target.id), {
    success: t("instances.toasts.started", { name: target.name }),
  });
}

async function openCoreFolder(): Promise<void> {
  try {
    await openInstanceCoreFolder(props.instanceId);
  } catch (cause) {
    showErrorToast(cause);
  }
}

async function openInBrowser(): Promise<void> {
  if (!directWebuiUrl.value) {
    return;
  }
  try {
    await openExternalUrl(directWebuiUrl.value);
  } catch (cause) {
    showErrorToast(cause);
  }
}

watch(
  () =>
    instance.value && showIframe.value
      ? `${instance.value.id}|${instance.value.state}|${instance.value.port}|${instance.value.configured_port}|${instance.value.configured_host}`
      : "",
  async (key) => {
    proxyUrl.value = "";
    if (!key || !instance.value) {
      return;
    }
    const id = instance.value.id;
    try {
      const url = await getWebuiProxyUrl(id);
      if (instance.value?.id === id && showIframe.value) {
        proxyUrl.value = url;
      }
    } catch {
      proxyUrl.value = "";
    }
  },
  { immediate: true },
);

watch(
  () => (showIframe.value ? webuiUrl.value : ""),
  (url) => {
    if (url !== "") {
      startFrameLoad();
    } else {
      clearLoadTimer();
      frameState.value = "idle";
    }
  },
  { immediate: true },
);

// Authenticates the tab-shortcut bridge: only the window of the live
// embedded WebUI frame may drive launcher tabs. The ref watcher swaps the
// registration on iframe reloads (`:key` remount) and removal.
watch(iframeRef, (frame, previous) => {
  unregisterEmbeddedWebuiFrame(previous);
  registerEmbeddedWebuiFrame(frame);
});

onMounted(() => {
  // The store initializes at app startup; this re-attempts after a failed
  // init (the store resets its init promise on failure) so the live step
  // status recovers whenever this view opens.
  void initTasks();
});

onBeforeUnmount(() => {
  clearLoadTimer();
  unregisterEmbeddedWebuiFrame(iframeRef.value);
});
</script>

<template>
  <div v-if="instance" class="instance-webui">
    <div class="instance-webui__toolbar">
      <div class="instance-webui__quick-actions">
        <template v-if="instance.state === 'running'">
          <v-btn
            icon="mdi-stop"
            color="warning"
            variant="text"
            size="small"
            :aria-label="t('instances.actions.stop')"
            :disabled="maintenanceActive || lifecycleBusy"
            :loading="stopBusy"
            @click="stopFromToolbar"
          />
          <v-btn
            icon="mdi-restart"
            variant="text"
            size="small"
            :aria-label="t('instances.actions.restart')"
            :disabled="maintenanceActive || lifecycleBusy"
            :loading="restartBusy"
            @click="restartFromToolbar"
          />
        </template>
        <v-btn
          v-else-if="instance.state === 'stopped'"
          icon="mdi-play"
          color="primary"
          variant="text"
          size="small"
          :aria-label="t('instances.actions.start')"
          :disabled="maintenanceActive || lifecycleBusy"
          :loading="startBusy"
          @click="startFromEmpty"
        />
        <v-progress-circular
          v-else
          indeterminate
          color="primary"
          size="20"
          width="2"
          :aria-label="
            instance.state === 'starting'
              ? t('instances.webui.starting')
              : t('instances.webui.stopping')
          "
        />
      </div>
      <span class="instance-webui__version">{{ instance.version }}</span>
      <span class="instance-webui__address page-mono" :title="webuiUrl">
        {{ webuiUrl }}
      </span>
      <v-spacer />
      <v-btn
        icon="mdi-refresh"
        variant="text"
        size="small"
        :aria-label="t('instances.webui.aria.refresh')"
        :disabled="!showIframe"
        @click="reloadFrame"
      />
      <v-btn
        icon="mdi-open-in-new"
        variant="text"
        size="small"
        :aria-label="t('instances.actions.openInBrowser')"
        :disabled="!instance.dashboard_enabled"
        @click="openInBrowser"
      />
      <v-btn
        icon="mdi-folder-open-outline"
        variant="text"
        size="small"
        :aria-label="t('instances.actions.openCoreFolder')"
        @click="openCoreFolder"
      />
    </div>

    <div class="instance-webui__content">
      <div v-if="showIframe" class="instance-webui__frame-wrap">
        <iframe
          ref="iframeRef"
          :key="frameKey"
          :src="webuiUrl"
          title="AstrBot WebUI"
          allow="clipboard-write; microphone; autoplay; fullscreen"
          class="instance-webui__frame"
          @load="handleFrameLoad"
        />
        <div v-if="frameState === 'error'" class="instance-webui__overlay">
          <v-icon
            icon="mdi-alert-circle-outline"
            size="36"
            color="warning"
          />
          <p class="instance-webui__overlay-text">
            {{ t("instances.webui.loadTimeout") }}
          </p>
          <div class="instance-webui__overlay-actions">
            <v-btn
              variant="tonal"
              color="primary"
              prepend-icon="mdi-refresh"
              @click="reloadFrame"
            >
              {{ t("common.actions.retry") }}
            </v-btn>
            <v-btn
              variant="text"
              prepend-icon="mdi-open-in-new"
              @click="openInBrowser"
            >
              {{ t("instances.actions.openInBrowser") }}
            </v-btn>
          </div>
        </div>
      </div>

      <PageRow layout="center" v-else class="instance-webui__state">
        <EmptyState
          v-if="!instance.dashboard_enabled"
          :text="t('instances.webui.disabled')"
          icon="mdi-web-off"
        >
          <v-btn
            variant="tonal"
            prepend-icon="mdi-folder-open-outline"
            @click="openCoreFolder"
          >
            {{ t("instances.actions.openCoreFolder") }}
          </v-btn>
        </EmptyState>

        <EmptyState
          v-else-if="instance.state === 'stopped'"
          :text="t('instances.webui.notRunning')"
          icon="mdi-power"
        >
          <v-btn
            color="primary"
            variant="flat"
            prepend-icon="mdi-play"
            :disabled="maintenanceActive"
            :loading="startBusy"
            @click="startFromEmpty"
          >
            {{ t("instances.actions.start") }}
          </v-btn>
        </EmptyState>

        <EmptyState
          v-else
          :text="lifecycleStatusText"
          icon="mdi-progress-clock"
        />
      </PageRow>
    </div>

    <TaskProgressDialog
      :model-value="deployDialogOpen"
      :title="t('instances.deploy.title')"
      :message="
        translateDynamicKey(
          activeDeploy?.message_key,
          activeDeploy?.message ?? '',
        )
      "
      :progress="activeDeploy?.progress ?? null"
    />
  </div>
</template>

<style scoped>
.instance-webui {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
}

.instance-webui__toolbar {
  display: flex;
  align-items: center;
  gap: 8px;
  box-sizing: border-box;
  flex: 0 0 48px;
  height: 48px;
  padding: 0 12px;
  background: rgb(var(--v-theme-surface));
}

.instance-webui__quick-actions {
  display: flex;
  align-items: center;
  gap: 2px;
  flex: 0 0 auto;
}

.instance-webui__version {
  flex: 0 0 auto;
  color: rgba(var(--v-theme-on-surface), 0.72);
  font-size: 0.8rem;
  font-weight: 600;
  white-space: nowrap;
}

.instance-webui__address {
  min-width: 0;
  overflow: hidden;
  color: rgba(var(--v-theme-on-surface), 0.56);
  font-size: 0.78rem;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.instance-webui__content {
  position: relative;
  display: flex;
  flex: 1 1 auto;
  min-height: 0;
}

.instance-webui__frame-wrap {
  position: relative;
  flex: 1 1 auto;
  min-height: 0;
}

.instance-webui__frame {
  display: block;
  width: 100%;
  height: 100%;
  border: none;
  background: #ffffff;
}

.instance-webui__overlay {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  padding: 24px;
  background: rgb(var(--v-theme-surface));
}

.instance-webui__overlay-text {
  margin: 0;
  color: rgba(var(--v-theme-on-surface), 0.72);
  font-size: 0.9rem;
}

.instance-webui__overlay-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.instance-webui__state {
  flex: 1 1 auto;
  min-height: 0;
}

.instance-webui__state :deep(.empty-state) {
  width: 100%;
}
</style>
