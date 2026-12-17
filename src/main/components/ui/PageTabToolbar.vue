<template>
  <div class="page-tab-toolbar">
    <div class="page-tab-toolbar__scroll">
      <nav class="page-tab-toolbar__list" role="tablist" :aria-label="label">
        <slot />
      </nav>
    </div>
    <slot name="actions" />
  </div>
</template>

<script setup lang="ts">
defineProps<{ label: string }>();
</script>

<style scoped>
.page-tab-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  margin-bottom: 16px;
}

.page-tab-toolbar__scroll {
  min-width: 0;
  overflow-x: auto;
  scrollbar-width: none;
}

.page-tab-toolbar__scroll::-webkit-scrollbar {
  display: none;
}

.page-tab-toolbar__list {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  min-width: max-content;
}
</style>
