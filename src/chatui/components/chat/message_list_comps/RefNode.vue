<!-- Ported from AstrBot dashboard (MIT, CodedThemes); see src/chatui/LICENSE. -->
<template>
  <v-chip
    v-if="resultData"
    class="ref-chip"
    size="x-small"
    variant="flat"
    :style="chipStyle"
    :href="url || undefined"
    target="_blank"
    :disabled="!url"
    clickable
    @click.prevent="openLink"
  >
    <v-icon start size="x-small" color>mdi-link-variant</v-icon>
    <span>{{ domain || resultData.title || refIndex }}</span>
  </v-chip>
</template>

<script setup>
import { computed, inject, unref, useSlots } from "vue";
import { openExternalUrl } from "../../../../main/services/app";
import { showErrorToast } from "../../../../main/stores/toast";
import { isHttpUrl } from "../../../../main/utils/network";

const props = defineProps({
  node: {
    type: Object,
    default: null,
  },
});

const slots = useSlots();
const injectedIsDark = inject("isDark", false);
const webSearchResults = inject("webSearchResults", () => ({}));

const isDark = computed(() => Boolean(unref(injectedIsDark)));
const refIndex = computed(() => {
  const nodeContent = props.node?.content?.trim();
  if (nodeContent) return nodeContent;
  return slotText(slots.default?.()).trim();
});

const resultData = computed(() => {
  if (!refIndex.value) return null;
  const results =
    typeof webSearchResults === "function"
      ? webSearchResults()
      : webSearchResults;
  return results?.[refIndex.value] || null;
});

const url = computed(() => {
  const raw = resultData.value?.url;
  const candidate = typeof raw === "string" ? raw.trim() : "";
  return isHttpUrl(candidate) ? candidate : "";
});

const domain = computed(() => {
  if (!url.value) return "";
  try {
    const urlObj = new URL(url.value);
    return urlObj.hostname.replace(/^www\./, "");
  } catch (e) {
    return "";
  }
});

const chipStyle = computed(() => ({
  backgroundColor: isDark.value
    ? "rgba(var(--v-theme-on-surface), 0.08)"
    : "rgba(var(--v-theme-on-surface), 0.04)",
  color: isDark.value
    ? "rgba(var(--v-theme-on-surface), 0.62)"
    : "rgba(var(--v-theme-on-surface), 0.72)",
}));

async function openLink() {
  if (!url.value) return;
  try {
    await openExternalUrl(url.value);
  } catch (error) {
    showErrorToast(error);
  }
}

function slotText(nodes = []) {
  return nodes
    .map((node) => {
      if (typeof node.children === "string") return node.children;
      if (Array.isArray(node.children)) return slotText(node.children);
      return "";
    })
    .join("");
}
</script>

<style scoped>
.ref-chip {
  margin: 0 2px;
  cursor: pointer;
  text-decoration: none;
  transition: opacity;
  margin-left: 4px;
}

.ref-chip:hover {
  opacity: 0.8;
}
</style>
