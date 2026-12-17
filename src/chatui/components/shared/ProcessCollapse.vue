<!-- Ported from AstrBot dashboard (MIT, CodedThemes); see src/chatui/LICENSE. -->
<template>
  <div
    class="process-collapse"
    :class="{ 'is-expanded': expanded }"
    :aria-hidden="!expanded"
    :inert="expanded ? undefined : true"
  >
    <div class="process-collapse-inner">
      <slot />
    </div>
  </div>
</template>

<script setup lang="ts">
import "./processCollapse.css";

defineProps<{ expanded: boolean }>();
</script>
