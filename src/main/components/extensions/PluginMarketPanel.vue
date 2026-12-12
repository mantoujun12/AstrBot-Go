<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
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
} from "../../services/plugins";
import { showErrorToast, showToast } from "../../stores/toast";
import { isSamePlugin } from "../../utils/plugins";
import type { InstancePlugin, PluginMarketItem } from "../../types/plugins";

type MarketSort = "default" | "downloads" | "stars" | "updated";

const MARKET_PAGE_SIZE = 30;

const props = defineProps<{
  instanceId: string | null;
  instanceName: string;
  canManage: boolean;
  search: string;
}>();

const { t } = useI18n();

const category = ref<string>("all");
const categories = ref<{ id: string; name: string }[]>([]);
const sort = ref<MarketSort>("default");

const loading = ref(false);
const error = ref<string | null>(null);
const items = ref<PluginMarketItem[]>([]);
const total = ref(0);
const page = ref(1);

const pendingInstall = ref<PluginMarketItem | null>(null);
const installing = ref(false);

/** Installed plugins of the shared target instance, for card badges. */
const installedPlugins = ref<InstancePlugin[]>([]);

const totalPages = computed(() =>
  Math.max(1, Math.ceil(total.value / MARKET_PAGE_SIZE)),
);

const categoryItems = computed(() => [
  { title: t("plugins.allCategories"), value: "all" },
  ...categories.value.map((entry) => ({ title: entry.name, value: entry.id })),
]);

const sortItems = computed<{ title: string; value: MarketSort }[]>(() => [
  { title: t("plugins.sort.default"), value: "default" },
  { title: t("plugins.sort.downloads"), value: "downloads" },
  { title: t("plugins.sort.stars"), value: "stars" },
  { title: t("plugins.sort.updated"), value: "updated" },
]);

/** Install is possible only with a selected, stopped target instance. */
const canInstall = computed(
  () => props.instanceId !== null && props.canManage && !installing.value,
);

function pluginTitle(item: PluginMarketItem): string {
  return item.display_name?.trim() || item.name;
}

function formatCount(value: number): string {
  return value.toLocaleString();
}

let loadGeneration = 0;
let installedGeneration = 0;

/** Fetch the current page, replacing the grid instead of appending. */
async function load(): Promise<void> {
  // Paging and search debounce can overlap; only the newest request may win.
  const generation = ++loadGeneration;
  loading.value = true;
  error.value = null;
  try {
    const result = await fetchPluginMarket(
      page.value,
      MARKET_PAGE_SIZE,
      props.search.trim() || undefined,
      category.value === "all" ? undefined : category.value,
      sort.value === "default" ? undefined : sort.value,
    );
    if (generation !== loadGeneration) {
      return;
    }
    categories.value = result.categories.map((entry) => ({
      id: entry.id,
      name: entry.name,
    }));
    total.value = result.total;
    items.value = result.items;
  } catch (requestError) {
    if (generation === loadGeneration) {
      error.value = toUserMessage(requestError);
    }
  } finally {
    if (generation === loadGeneration) {
      loading.value = false;
    }
  }
}

function goToPage(target: number): void {
  page.value = Math.min(Math.max(target, 1), totalPages.value);
  void load();
}

function retry(): void {
  void load();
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

/** Fall back to the app favicon when a market logo fails to load. */
function onLogoError(event: Event): void {
  const target = event.target as HTMLImageElement;
  if (!target.src.endsWith(faviconUrl)) {
    target.src = faviconUrl;
  }
}

async function loadTargetInstalled(): Promise<void> {
  const target = props.instanceId;
  // Only the newest request may write the list; the instance watcher clears
  // stale badges immediately, and a failed lookup keeps confirmed badges.
  const generation = ++installedGeneration;
  if (!target) {
    return;
  }
  try {
    const installed = await listInstancePlugins(target);
    if (generation === installedGeneration) {
      installedPlugins.value = installed;
    }
  } catch {
    // Badges are cosmetic; do not strip confirmed installs on failure.
  }
}

function isInstalled(item: PluginMarketItem): boolean {
  return installedPlugins.value.some((plugin) => isSamePlugin(plugin, item));
}

function confirmInstall(item: PluginMarketItem): void {
  if (!item.download_url || installing.value) {
    return;
  }
  pendingInstall.value = item;
}

async function performInstall(): Promise<void> {
  const item = pendingInstall.value;
  const target = props.instanceId;
  if (!item || !target || installing.value) {
    return;
  }
  installing.value = true;
  try {
    const plugin = await installInstancePlugin(target, {
      download_url: item.download_url ?? "",
    });
    showToast(t("plugins.toasts.installed", { name: pluginTitle(item) }));
    pendingInstall.value = null;
    if (props.instanceId === target) {
      // A list query that started before the install can return without
      // this plugin; invalidate it, show the badge now, and re-sync the
      // target's full list.
      installedGeneration += 1;
      installedPlugins.value = [
        ...installedPlugins.value.filter((entry) => entry.dir_name !== plugin.dir_name),
        plugin,
      ];
      void loadTargetInstalled();
    }
  } catch (requestError) {
    showErrorToast(requestError);
  } finally {
    installing.value = false;
  }
}

watch(
  () => props.instanceId,
  () => {
    pendingInstall.value = null;
    // Drop the previous target's badges right away so a slow response cannot
    // paint them onto the new target; loadTargetInstalled re-syncs it.
    installedPlugins.value = [];
    void loadTargetInstalled();
  },
  { immediate: true },
);

let searchTimer: ReturnType<typeof setTimeout> | undefined;

watch(() => props.search, () => {
  clearTimeout(searchTimer);
  searchTimer = setTimeout(() => {
    goToPage(1);
  }, 300);
});

watch(category, () => {
  goToPage(1);
});

watch(sort, () => {
  goToPage(1);
});

onBeforeUnmount(() => {
  clearTimeout(searchTimer);
});

void load();
</script>

<template>
  <div class="plugin-market">
    <div class="plugin-market__filters">
      <div class="plugin-market__categories" role="group" :aria-label="t('plugins.category')">
        <v-chip-group v-model="category" mandatory filter selected-class="text-primary">
          <v-chip
            v-for="item in categoryItems"
            :key="item.value"
            :value="item.value"
            size="small"
            variant="tonal"
          >
            {{ item.title }}
          </v-chip>
        </v-chip-group>
      </div>
      <div class="plugin-market__sort">
        <v-select
          v-model="sort"
          :items="sortItems"
          :label="t('plugins.sort.label')"
          variant="outlined"
          density="compact"
          hide-details
          class="plugin-market__sort-select"
        />
        <v-tooltip location="top" :text="t('plugins.refresh')">
          <template #activator="{ props: tooltipProps }">
            <v-btn
              v-bind="tooltipProps"
              icon="mdi-refresh"
              variant="text"
              size="small"
              :loading="loading"
              :disabled="loading"
              :aria-label="t('plugins.refresh')"
              @click="retry()"
            />
          </template>
        </v-tooltip>
      </div>
    </div>

    <v-progress-linear
      v-if="loading"
      indeterminate
      color="primary"
      height="5"
      rounded
      class="plugin-market__progress"
    />
    <v-alert
      v-else-if="error"
      type="error"
      variant="tonal"
      density="comfortable"
    >
      {{ error }}
      <template #append>
        <v-btn variant="text" size="small" color="primary" @click="retry()">
          {{ t("common.actions.retry") }}
        </v-btn>
      </template>
    </v-alert>
    <EmptyState
      v-else-if="items.length === 0"
      :text="t('plugins.market.empty')"
      icon="mdi-puzzle-outline"
    />
    <template v-else>
      <div class="plugin-market__grid">
        <article
          v-for="item in items"
          :key="item.plugin_id"
          class="plugin-card page-card"
        >
          <div class="plugin-card__head">
            <img
              v-if="item.logo_url"
              :src="item.logo_url"
              alt=""
              class="plugin-card__logo"
              loading="lazy"
              @error="onLogoError"
            />
            <img
              v-else
              :src="faviconUrl"
              alt=""
              class="plugin-card__logo"
            />
            <div class="plugin-card__heading">
              <div class="plugin-card__title-row">
                <p class="plugin-card__title">{{ pluginTitle(item) }}</p>
                <v-chip
                  v-if="item.official"
                  size="x-small"
                  variant="tonal"
                  color="primary"
                >
                  {{ t("plugins.official") }}
                </v-chip>
              </div>
              <p class="plugin-card__author">{{ item.author }}</p>
            </div>
          </div>
          <p class="plugin-card__desc">{{ item.description || "—" }}</p>
          <div class="plugin-card__meta">
            <span
              class="page-nums plugin-card__stat"
              :title="t('plugins.downloads', { count: formatCount(item.downloads) })"
            >
              <v-icon icon="mdi-download-outline" size="14" aria-hidden="true" />
              {{ formatCount(item.downloads) }}
            </span>
            <span
              class="page-nums plugin-card__stat"
              :title="t('plugins.stars', { count: formatCount(item.github_stars) })"
            >
              <v-icon icon="mdi-star-outline" size="14" aria-hidden="true" />
              {{ formatCount(item.github_stars) }}
            </span>
            <v-chip v-if="item.latest_version" size="x-small" variant="tonal">
              v{{ item.latest_version }}
            </v-chip>
            <v-chip
              v-if="item.astrbot_version"
              size="x-small"
              variant="tonal"
              color="warning"
              :title="t('plugins.requiresVersion')"
            >
              {{ item.astrbot_version }}
            </v-chip>
          </div>
          <div class="plugin-card__actions">
            <v-spacer />
            <v-btn
              v-if="item.repository_url"
              variant="tonal"
              color="primary"
              size="small"
              prepend-icon="mdi-github"
              :aria-label="t('plugins.openRepo')"
              @click="openRepo(item.repository_url)"
            >
              {{ t("plugins.repo") }}
            </v-btn>
            <v-tooltip
              v-if="!isInstalled(item)"
              location="top"
              :text="!instanceId ? t('extensions.noInstance') : t('plugins.instanceRunning')"
              :disabled="canInstall || installing"
            >
              <template #activator="{ props: tooltipProps }">
                <div>
                  <v-btn
                    v-bind="tooltipProps"
                    color="primary"
                    variant="flat"
                    size="small"
                    :disabled="!canInstall || !item.download_url"
                    @click="confirmInstall(item)"
                  >
                    {{ t("plugins.install") }}
                  </v-btn>
                </div>
              </template>
            </v-tooltip>
            <v-btn v-else color="success" variant="flat" size="small" disabled>
              {{ t("plugins.installed") }}
            </v-btn>
          </div>
        </article>
      </div>
      <div v-if="totalPages > 1" class="plugin-market__pagination">
        <v-pagination
          :model-value="page"
          :length="totalPages"
          :total-visible="7"
          size="small"
          @update:model-value="goToPage"
        />
      </div>
    </template>

    <ConfirmDialog
      :model-value="pendingInstall !== null"
      :title="t('plugins.installConfirm.title')"
      :message="
        pendingInstall
          ? t('plugins.installConfirm.message', {
              name: pluginTitle(pendingInstall),
              instance: instanceName,
            })
          : ''
      "
      :confirm-label="t('plugins.install')"
      :confirm-disabled="!instanceId"
      :loading="installing"
      max-width="520"
      @update:model-value="(value: boolean) => !value && (pendingInstall = null)"
      @confirm="performInstall"
    />
  </div>
</template>

<style scoped>
.plugin-market__filters {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
  margin-bottom: 12px;
}

.plugin-market__categories {
  flex: 1 1 320px;
  min-width: 0;
}

.plugin-market__sort {
  display: flex;
  align-items: center;
  gap: 4px;
  flex: 0 0 auto;
}

.plugin-market__sort-select {
  width: 180px;
}

.plugin-market__progress {
  margin-bottom: 12px;
}

.plugin-market__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
  gap: 12px;
}

.plugin-market__pagination {
  display: flex;
  justify-content: center;
  margin-top: 16px;
}
</style>
