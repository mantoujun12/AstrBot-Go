<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import PageHeader from "../components/common/PageHeader.vue";
import InstalledPluginsPanel from "../components/extensions/InstalledPluginsPanel.vue";
import PluginMarketPanel from "../components/extensions/PluginMarketPanel.vue";
import SkillsPanel from "../components/extensions/SkillsPanel.vue";
import { useLauncherStore } from "../stores/launcher";

type ExtensionTab = "plugins" | "skills";
type PluginSubTab = "installed" | "market";

const { t } = useI18n();
const { instances } = useLauncherStore();

const tabs = [
  { value: "plugins", icon: "mdi-puzzle-outline", label: "extensions.tabs.plugins" },
  { value: "skills", icon: "mdi-lightning-bolt-outline", label: "extensions.tabs.skills" },
] as const satisfies readonly { value: ExtensionTab; icon: string; label: string }[];

const pluginTabs = [
  { value: "installed", label: "plugins.tabs.installed" },
  { value: "market", label: "plugins.tabs.market" },
] as const satisfies readonly { value: PluginSubTab; label: string }[];

const activeTab = ref<ExtensionTab>("plugins");
const pluginSubTab = ref<PluginSubTab>("installed");
const skillsPanel = ref<InstanceType<typeof SkillsPanel> | null>(null);

/** One shared target instance for the market, installed, and skills panels. */
const instanceId = ref<string | null>(null);

watch(
  instances,
  (list) => {
    if (instanceId.value && list.some((instance) => instance.id === instanceId.value)) {
      return;
    }
    instanceId.value =
      (list.find((instance) => instance.state === "stopped") ?? list[0])?.id ?? null;
  },
  { immediate: true },
);

const selectedInstance = computed(
  () => instances.value.find((instance) => instance.id === instanceId.value) ?? null,
);

/** Installs, uninstalls, and skill edits require a stopped instance. */
const canManage = computed(() => selectedInstance.value?.state === "stopped");

const marketSearch = ref("");
const installedSearch = ref("");

/** Reads and writes the search query of the currently visible plugin sub-tab. */
const pluginSearch = computed<string>({
  get: () => (pluginSubTab.value === "market" ? marketSearch.value : installedSearch.value),
  set: (value: string | null) => {
    const next = value ?? "";
    if (pluginSubTab.value === "market") {
      marketSearch.value = next;
    } else {
      installedSearch.value = next;
    }
  },
});

const skillsSearch = ref("");

/** The toolbar search edits the query of the currently visible tab. */
const activeSearch = computed<string>({
  get: () => (activeTab.value === "skills" ? skillsSearch.value : pluginSearch.value),
  set: (value: string | null) => {
    if (activeTab.value === "skills") {
      skillsSearch.value = value ?? "";
    } else {
      pluginSearch.value = value ?? "";
    }
  },
});
</script>

<template>
  <div class="page-shell extensions-view">
    <PageHeader :title="t('shell.nav.extensions')">
      <template #actions>
        <v-btn
          v-if="activeTab === 'skills'"
          color="primary"
          variant="flat"
          prepend-icon="mdi-upload"
          :disabled="!instanceId || !canManage"
          @click="skillsPanel?.openUpload()"
        >
          {{ t("skills.upload") }}
        </v-btn>
      </template>
    </PageHeader>

    <div class="extensions-view__toolbar">
      <div class="extensions-view__tabs-scroll">
        <nav
          class="extensions-view__tabs"
          role="tablist"
          :aria-label="t('shell.nav.extensions')"
        >
          <button
            v-for="tab in tabs"
            :key="tab.value"
            :id="`extensions-tab-${tab.value}`"
            type="button"
            class="extensions-view__tab"
            :class="{ 'extensions-view__tab--active': activeTab === tab.value }"
            role="tab"
            :aria-selected="activeTab === tab.value"
            :aria-controls="`extensions-panel-${tab.value}`"
            @click="activeTab = tab.value"
          >
            <v-icon :icon="tab.icon" size="16" aria-hidden="true" />
            <span>{{ t(tab.label) }}</span>
          </button>
        </nav>
      </div>
      <v-text-field
        v-model="activeSearch"
        :label="activeTab === 'skills' ? t('skills.search') : t('plugins.search')"
        prepend-inner-icon="mdi-magnify"
        variant="outlined"
        density="compact"
        hide-details
        clearable
        class="extensions-view__search"
      />
      <v-select
        v-model="instanceId"
        :items="instances"
        item-title="name"
        item-value="id"
        :label="t('plugins.instance')"
        variant="outlined"
        density="compact"
        hide-details
        class="extensions-view__instance"
      />
    </div>

    <v-alert
      v-if="selectedInstance && !canManage"
      type="warning"
      variant="tonal"
      density="comfortable"
      class="extensions-view__banner"
    >
      {{
        t(activeTab === "skills" ? "skills.instanceRunning" : "plugins.instanceRunning")
      }}
    </v-alert>

    <div
      v-if="activeTab === 'plugins'"
      id="extensions-panel-plugins"
      role="tabpanel"
      aria-labelledby="extensions-tab-plugins"
    >
      <div class="extensions-view__subtabs-row">
        <nav
          class="extensions-view__subtabs"
          role="tablist"
          :aria-label="t('extensions.tabs.plugins')"
        >
          <button
            v-for="tab in pluginTabs"
            :key="tab.value"
            :id="`extensions-plugin-tab-${tab.value}`"
            type="button"
            role="tab"
            :aria-controls="`extensions-plugin-panel-${tab.value}`"
            :aria-selected="pluginSubTab === tab.value"
            :class="{ 'extensions-view__subtab--active': pluginSubTab === tab.value }"
            @click="pluginSubTab = tab.value"
          >
            {{ t(tab.label) }}
          </button>
        </nav>
      </div>
      <div
        :id="`extensions-plugin-panel-${pluginSubTab}`"
        role="tabpanel"
        :aria-labelledby="`extensions-plugin-tab-${pluginSubTab}`"
      >
        <PluginMarketPanel
          v-if="pluginSubTab === 'market'"
          :instance-id="instanceId"
          :instance-name="selectedInstance?.name ?? ''"
          :can-manage="canManage"
          :search="marketSearch"
        />
        <InstalledPluginsPanel
          v-else
          :instance-id="instanceId"
          :can-manage="canManage"
          :search="installedSearch"
        />
      </div>
    </div>
    <div
      v-else
      id="extensions-panel-skills"
      role="tabpanel"
      aria-labelledby="extensions-tab-skills"
    >
      <SkillsPanel
        ref="skillsPanel"
        :instance-id="instanceId"
        :instance-name="selectedInstance?.name ?? ''"
        :can-manage="canManage"
        :search="skillsSearch"
      />
    </div>
  </div>
</template>

<style scoped>
.extensions-view__toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  margin-bottom: 16px;
}

.extensions-view__tabs-scroll {
  min-width: 0;
  overflow-x: auto;
  scrollbar-width: none;
}

.extensions-view__tabs-scroll::-webkit-scrollbar {
  display: none;
}

.extensions-view__tabs {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  min-width: max-content;
}

.extensions-view__tab {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 34px;
  padding: 0 12px;
  border: 0;
  border-radius: var(--astrbot-radius-control);
  background: none;
  color: rgba(var(--v-theme-on-surface), 0.58);
  font-family: inherit;
  font-size: 0.8125rem;
  font-weight: 500;
  cursor: pointer;
}

.extensions-view__tab:hover {
  background: rgba(var(--v-theme-on-surface), 0.045);
  color: rgba(var(--v-theme-on-surface), 0.78);
}

.extensions-view__tab:focus-visible {
  outline: 2px solid rgb(var(--v-theme-primary));
  outline-offset: -2px;
}

.extensions-view__tab--active {
  background: rgba(var(--v-theme-on-surface), 0.065);
  color: rgba(var(--v-theme-on-surface), 0.86);
}

.extensions-view__tab--active:hover {
  background: rgba(var(--v-theme-on-surface), 0.09);
  color: rgba(var(--v-theme-on-surface), 0.9);
}

.extensions-view__instance {
  flex: 0 1 240px;
  min-width: 180px;
  max-width: 280px;
}

.extensions-view__banner {
  margin-bottom: 12px;
}

.extensions-view__subtabs-row {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
  margin-bottom: 12px;
}

.extensions-view__subtabs {
  display: flex;
  align-items: flex-end;
  gap: 0;
}

.extensions-view__subtabs button {
  height: 42px;
  padding: 0 10px;
  border: 0;
  border-bottom: 2px solid transparent;
  background: none;
  color: rgba(var(--v-theme-on-surface), 0.54);
  font-family: inherit;
  font-size: 1.125rem;
  font-weight: 650;
  cursor: pointer;
}

.extensions-view__subtabs button:hover {
  color: rgba(var(--v-theme-on-surface), 0.78);
}

.extensions-view__subtabs button:focus-visible {
  outline: 2px solid rgb(var(--v-theme-primary));
  outline-offset: -2px;
}

.extensions-view__subtabs button.extensions-view__subtab--active {
  color: rgba(var(--v-theme-on-surface), 0.92);
  border-bottom-color: rgba(var(--v-theme-on-surface), 0.5);
}

.extensions-view__search {
  flex: 0 1 320px;
  min-width: 200px;
  max-width: 320px;
  margin-left: auto;
}
</style>
