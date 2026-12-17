<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { onMounted, ref } from "vue";
import { getAppVersion, openExternalUrl } from "../../services/app";
import { toUserMessage } from "../../services/errors";
import { showToast } from "../../stores/toast";

const CURRENT_MAIN_RELEASE_URL =
  "https://github.com/mantoujun12/AstrBot-Go/releases/latest";
const LEGACY_RELEASE_URL =
  "https://github.com/mantoujun12/AstrBot-Go/releases/tag/v0.7.1";

const { t } = useI18n();
const visible = ref(false);

onMounted(async () => {
  try {
    const version = await getAppVersion();
    visible.value = version.replace(/^v/, "") === "0.7.0";
  } catch {
    visible.value = false;
  }
});

async function open(url: string): Promise<void> {
  try {
    await openExternalUrl(url);
  } catch (cause) {
    showToast(
      t("settings.about.openLinkFailed", { detail: toUserMessage(cause) }),
      "error",
    );
  }
}
</script>

<template>
  <div v-if="visible" class="launcher-update-migration">
    <p class="launcher-update-migration__text">
      {{ t("launcherUpdate.migration.message") }}
    </p>
    <div class="launcher-update-migration__actions">
      <v-btn
        variant="text"
        color="primary"
        size="small"
        append-icon="mdi-open-in-new"
        @click="open(CURRENT_MAIN_RELEASE_URL)"
      >
        {{ t("launcherUpdate.migration.main") }}
      </v-btn>
      <v-btn
        variant="text"
        color="primary"
        size="small"
        append-icon="mdi-open-in-new"
        @click="open(LEGACY_RELEASE_URL)"
      >
        {{ t("launcherUpdate.migration.legacy") }}
      </v-btn>
    </div>
  </div>
</template>

<style scoped>
.launcher-update-migration {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 16px;
  align-items: center;
}

.launcher-update-migration__text {
  flex: 1 1 260px;
  margin: 0;
  color: rgba(var(--v-theme-on-surface), 0.72);
  font-size: 0.78rem;
  line-height: 1.45;
}

.launcher-update-migration__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 8px;
  align-items: center;
}
</style>
