<script setup lang="ts">
withDefaults(defineProps<{ as?: "div" | "span" }>(), { as: "div" });
</script>

<template>
  <component :is="as" class="page-cell">
    <slot />
  </component>
</template>
