<script setup lang="ts">
defineProps<{ kind?: "table" | "flat-table" }>();
</script>

<template>
  <v-card v-if="kind === 'flat-table'" variant="flat" class="page-table-card">
    <slot />
  </v-card>
  <div v-else :class="kind === 'table' ? 'page-table-card' : 'page-card'">
    <slot />
  </div>
</template>
