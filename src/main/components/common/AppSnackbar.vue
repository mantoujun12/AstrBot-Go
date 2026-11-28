<script setup lang="ts">
import { computed } from "vue";
import { useToastStore } from "../../stores/toast";

const { message, detail, type, visible, sequence } = useToastStore();

const color = computed(() => {
  if (type.value === "error") {
    return "error";
  }
  if (type.value === "info") {
    return "info";
  }
  if (type.value === "warning") {
    return "warning";
  }
  return "success";
});

// Toasts carrying a diagnostic detail (e.g. a startup-failure log tail) stay
// up longer so the extra lines can actually be read.
const timeout = computed(() => (detail.value !== null ? 8000 : 3200));
</script>

<template>
  <v-snackbar
    :key="sequence"
    v-model="visible"
    :color="color"
    :timeout="timeout"
    location="bottom"
    rounded="lg"
  >
    <div>{{ message }}</div>
    <pre v-if="detail" class="snackbar-detail">{{ detail }}</pre>
  </v-snackbar>
</template>

<style scoped>
.snackbar-detail {
  margin: 6px 0 0;
  max-height: 120px;
  overflow-y: auto;
  font-family: monospace;
  font-size: 0.72rem;
  line-height: 1.4;
  white-space: pre-wrap;
  word-break: break-word;
  opacity: 0.85;
}
</style>
