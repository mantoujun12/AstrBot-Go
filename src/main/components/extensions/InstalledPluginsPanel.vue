<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import ConfirmDialog from "../common/ConfirmDialog.vue";
import EmptyState from "../common/EmptyState.vue";
import faviconUrl from "../../assets/favicon.svg";
import { openExternalUrl } from "../../services/app";
import { toUserMessage } from "../../services/errors";
import {
  fetchPluginMarket,
  installInstancePlugin,
  listInstancePlugins,
  setInstancePluginEnabled,
  uninstallInstancePlugin,
} from "../../services/plugins";
import { showErrorToast, showToast } from "../../stores/toast";
import { isSamePlugin } from "../../utils/plugins";
import type { InstancePlugin } from "../../types/plugins";

const props = defineProps<{
  instanceId: string | null;
  canManage: boolean;
  search: string;
}>();

const { t } = useI18n();

const loading = ref(false);
const error = ref<string | null>(null);
const installed = ref<InstancePlugin[]>([]);

const togglingDir = ref<string | null>(null);
const updatingDir = ref<string | null>(null);

const pendingUninstall = ref<InstancePlugin | null>(null);
const uninstalling = ref(false);
const uninstallDeleteConfig = ref(false);
const uninstallDeleteData = ref(false);

const filtered = computed(() => {
  const query = props.search.trim().toLowerCase();
  if (!query) {
    return installed.value;
  }
  return installed.value.filter((plugin) =>
    [plugin.name, plugin.author ?? "", plugin.dir_name, plugin.desc ?? ""].some(
      (value) => value.toLowerCase().includes(query),
    ),
  );
});

let loadGeneration = 0;

async function loadInstalled(): Promise<void> {
  if (!props.instanceId) {
    installed.value = [];
    return;
  }
  // A fast instance switch can overlap loads; only the newest one may win.
  const generation = ++loadGeneration;
  loading.value = true;
  error.value = null;
  try {
    const result = await listInstancePlugins(props.instanceId);
    if (generation === loadGeneration) {
      installed.value = result;
    }
  } catch (requestError) {
    if (generation === loadGeneration) {
      installed.value = [];
      error.value = toUserMessage(requestError);
    }
  } finally {
    if (generation === loadGeneration) {
      loading.value = false;
    }
  }
}

async function openRepo(url: string | null): Promise<void> {
  if (!url) {
    return;
  }
  try {
    await openExternalUrl(url);
  } catch (cause) {
    showErrorToast(cause);
  }
}

async function togglePlugin(plugin: InstancePlugin, enabled: boolean): Promise<void> {
  if (!props.instanceId) {
    return;
  }
  togglingDir.value = plugin.dir_name;
  try {
    await setInstancePluginEnabled(props.instanceId, plugin.dir_name, enabled);
    plugin.enabled = enabled;
  } catch (requestError) {
    showErrorToast(requestError);
  } finally {
    togglingDir.value = null;
  }
}

function confirmUninstall(plugin: InstancePlugin): void {
  if (!props.canManage) {
    return;
  }
  uninstallDeleteConfig.value = false;
  uninstallDeleteData.value = false;
  pendingUninstall.value = plugin;
}

async function performUninstall(): Promise<void> {
  const plugin = pendingUninstall.value;
  if (!plugin || !props.instanceId) {
    return;
  }
  uninstalling.value = true;
  try {
    await uninstallInstancePlugin(
      props.instanceId,
      plugin.dir_name,
      uninstallDeleteConfig.value,
      uninstallDeleteData.value,
    );
    showToast(t("plugins.toasts.uninstalled", { name: plugin.name }));
    pendingUninstall.value = null;
    await loadInstalled();
  } catch (requestError) {
    showErrorToast(requestError);
  } finally {
    uninstalling.value = false;
  }
}

async function checkUpdate(plugin: InstancePlugin): Promise<void> {
  if (!props.canManage || !props.instanceId || updatingDir.value) {
    return;
  }
  updatingDir.value = plugin.dir_name;
  try {
    const page = await fetchPluginMarket(1, 20, plugin.name);
    const match = page.items.find((item) => isSamePlugin(plugin, item));
    if (!match?.download_url) {
      showToast(t("plugins.toasts.marketMissing"), "warning");
      return;
    }
    if (match.latest_version && match.latest_version === plugin.version) {
      showToast(t("plugins.toasts.upToDate", { version: match.latest_version }));
      return;
    }
    await installInstancePlugin(props.instanceId, {
      download_url: match.download_url,
    });
    showToast(
      t("plugins.toasts.updated", {
        name: plugin.name,
        version: match.latest_version ?? "",
      }),
    );
    await loadInstalled();
  } catch (requestError) {
    showErrorToast(requestError);
  } finally {
    updatingDir.value = null;
  }
}

watch(
  () => props.instanceId,
  () => {
    pendingUninstall.value = null;
    void loadInstalled();
  },
  { immediate: true },
);
</script>

<template>
  <div class="installed-plugins">
    <EmptyState
      v-if="!instanceId"
      :text="t('extensions.noInstance')"
      icon="mdi-cursor-default-click-outline"
    />
    <template v-else>
      <v-progress-linear
        v-if="loading"
        indeterminate
        color="primary"
        height="5"
        rounded
      />
      <v-alert v-else-if="error" type="error" variant="tonal" density="comfortable">
        {{ error }}
        <template #append>
          <v-btn variant="text" size="small" color="primary" @click="loadInstalled()">
            {{ t("common.actions.retry") }}
          </v-btn>
        </template>
      </v-alert>
      <EmptyState
        v-else-if="installed.length === 0"
        :text="t('plugins.installedList.empty')"
        icon="mdi-puzzle-outline"
      />
      <EmptyState
        v-else-if="filtered.length === 0"
        :text="t('plugins.installedList.searchEmpty')"
        icon="mdi-magnify"
      />
      <div v-else class="installed-plugins__grid">
        <article
          v-for="plugin in filtered"
          :key="plugin.dir_name"
          class="plugin-card page-card"
        >
          <div class="plugin-card__head">
            <img :src="faviconUrl" alt="" class="plugin-card__logo" />
            <div class="plugin-card__heading">
              <div class="plugin-card__title-row">
                <p class="plugin-card__title" :title="plugin.name">{{ plugin.name }}</p>
                <span v-if="plugin.version" class="plugin-card__version">
                  v{{ plugin.version }}
                </span>
                <v-chip
                  v-if="plugin.astrbot_version"
                  size="x-small"
                  variant="tonal"
                  color="warning"
                  :title="t('plugins.requiresVersion')"
                >
                  AstrBot {{ plugin.astrbot_version }}
                </v-chip>
              </div>
              <p class="plugin-card__author">
                {{ plugin.author || plugin.dir_name }}
              </p>
            </div>
            <v-switch
              :model-value="plugin.enabled"
              inset
              color="primary"
              hide-details
              density="compact"
              class="plugin-card__switch"
              :disabled="!canManage || togglingDir === plugin.dir_name"
              :aria-label="t('plugins.toggleAria', { name: plugin.name })"
              @update:model-value="(value: unknown) => togglePlugin(plugin, value === true)"
            />
          </div>
          <p class="plugin-card__desc">{{ plugin.desc || "—" }}</p>
          <div class="plugin-card__actions">
            <v-spacer />
            <v-tooltip v-if="plugin.repo" location="top">
              <template #activator="{ props: tooltipProps }">
                <v-btn
                  v-bind="tooltipProps"
                  icon="mdi-github"
                  variant="tonal"
                  color="primary"
                  size="small"
                  :aria-label="t('plugins.openRepo')"
                  @click="openRepo(plugin.repo)"
                />
              </template>
              {{ t("plugins.openRepo") }}
            </v-tooltip>
            <v-tooltip location="top">
              <template #activator="{ props: tooltipProps }">
                <v-btn
                  v-bind="tooltipProps"
                  icon="mdi-update"
                  variant="tonal"
                  color="primary"
                  size="small"
                  :loading="updatingDir === plugin.dir_name"
                  :disabled="!canManage || updatingDir !== null"
                  :aria-label="t('plugins.update')"
                  @click="checkUpdate(plugin)"
                />
              </template>
              {{ t("plugins.update") }}
            </v-tooltip>
            <v-tooltip location="top">
              <template #activator="{ props: tooltipProps }">
                <v-btn
                  v-bind="tooltipProps"
                  icon="mdi-delete-outline"
                  variant="tonal"
                  color="error"
                  size="small"
                  :disabled="!canManage"
                  :aria-label="t('plugins.uninstall')"
                  @click="confirmUninstall(plugin)"
                />
              </template>
              {{ t("plugins.uninstall") }}
            </v-tooltip>
          </div>
        </article>
      </div>
    </template>

    <ConfirmDialog
      :model-value="pendingUninstall !== null"
      :title="t('plugins.uninstallConfirm.title')"
      :message="
        pendingUninstall
          ? t('plugins.uninstallConfirm.message', { name: pendingUninstall.name })
          : ''
      "
      :confirm-label="t('plugins.uninstall')"
      color="error"
      :loading="uninstalling"
      @update:model-value="(value: boolean) => !value && (pendingUninstall = null)"
      @confirm="performUninstall"
    >
      <div class="installed-plugins__uninstall-options">
        <v-checkbox
          v-model="uninstallDeleteConfig"
          density="compact"
          color="primary"
          hide-details
          :label="t('plugins.uninstallConfirm.deleteConfig')"
        />
        <v-checkbox
          v-model="uninstallDeleteData"
          density="compact"
          color="primary"
          hide-details
          :label="t('plugins.uninstallConfirm.deleteData')"
        />
      </div>
    </ConfirmDialog>
  </div>
</template>

<style scoped>
.installed-plugins__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(380px, 1fr));
  gap: 12px;
}

.installed-plugins__uninstall-options {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
</style>
