<script setup lang="ts">
import PageSurface from "../ui/PageSurface.vue";
defineProps<{
  title: string;
  description: string;
  selectable?: boolean;
  selected?: boolean;
  selectAria?: string;
}>();

const emit = defineEmits<{ (event: "update:selected", value: boolean): void }>();
</script>

<template>
  <PageSurface class="skill-row" :class="{ 'skill-row--selected': selected }">
    <v-checkbox-btn
      v-if="selectable"
      :model-value="selected"
      density="compact"
      color="primary"
      hide-details
      :aria-label="selectAria"
      class="skill-row__select"
      @update:model-value="(value: unknown) => emit('update:selected', value === true)"
    />
    <div class="skill-row__body">
      <div class="skill-row__title-row">
        <span class="skill-row__title" :title="title">{{ title }}</span>
        <slot name="chips" />
      </div>
      <p class="skill-row__desc">{{ description || "—" }}</p>
    </div>
    <div class="skill-row__actions">
      <slot name="actions" />
    </div>
    <div class="skill-row__control">
      <slot name="control" />
    </div>
  </PageSurface>
</template>

<style scoped>
.skill-row {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 16px;
}

.skill-row--selected {
  background: rgba(var(--v-theme-primary), 0.06);
}

.skill-row__select {
  flex: none;
}

.skill-row__body {
  flex: 1 1 auto;
  min-width: 0;
}

.skill-row__title-row {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  flex-wrap: wrap;
}

.skill-row__title {
  font-size: 0.9375rem;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.skill-row__desc {
  margin: 0;
  color: rgba(var(--v-theme-on-surface), 0.62);
  font-size: 0.8125rem;
  line-height: 1.45;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.skill-row__actions,
.skill-row__control {
  flex: none;
}
</style>
