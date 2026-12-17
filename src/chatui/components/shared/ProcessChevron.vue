<!-- Ported from AstrBot dashboard (MIT, CodedThemes); see src/chatui/LICENSE. -->
<template>
  <ChevronRight
    class="process-chevron"
    :class="{ 'is-expanded': expanded }"
    aria-hidden="true"
  />
</template>

<script setup lang="ts">
import { ChevronRight } from "@lucide/vue";
import "./processCollapse.css";

defineProps<{ expanded: boolean }>();
</script>
