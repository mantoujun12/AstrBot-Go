<script setup lang="ts">
withDefaults(defineProps<{ as?: "div" | "section" }>(), { as: "section" });
</script>

<template>
  <component :is="as" class="page-section">
    <slot />
  </component>
</template>
