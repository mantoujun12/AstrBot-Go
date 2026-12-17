<script setup lang="ts">
import PageRow from "../ui/PageRow.vue";

defineProps<{
  title: string;
}>();
</script>

<template>
  <header class="page-header">
    <h1 class="page-header__title">{{ title }}</h1>
    <PageRow v-if="$slots.actions" layout="actions">
      <slot name="actions" />
    </PageRow>
  </header>
</template>

<style scoped>
.page-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 16px;
  flex-wrap: wrap;
}

.page-header__title {
  margin: 0;
  color: rgb(var(--v-theme-on-surface));
  font-size: 1.5rem;
  line-height: 1.2;
  font-weight: 600;
  letter-spacing: 0;
}
</style>
