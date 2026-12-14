<script setup lang="ts">
withDefaults(defineProps<{ as?: "div" | "section" }>(), { as: "div" });
</script>

<template>
  <component :is="as" class="page-shell">
    <slot />
  </component>
</template>
