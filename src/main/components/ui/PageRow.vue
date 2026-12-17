<script setup lang="ts">
withDefaults(defineProps<{ layout?: "wrap" | "between" | "center" | "actions" }>(), { layout: "wrap" });

const rowClasses = {
  wrap: "page-row",
  between: "page-row--between",
  center: "page-center",
  actions: "page-actions",
};
</script>

<template>
  <div :class="rowClasses[layout]">
    <slot />
  </div>
</template>
