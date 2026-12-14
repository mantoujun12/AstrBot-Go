<!-- Ported from AstrBot dashboard (MIT, CodedThemes); see src/chatui/LICENSE. -->
<template>
  <button class="process-toggle" type="button" :aria-expanded="expanded">
    <slot />
  </button>
</template>

<script setup lang="ts">
import "./processCollapse.css";

defineProps<{ expanded: boolean }>();
</script>
