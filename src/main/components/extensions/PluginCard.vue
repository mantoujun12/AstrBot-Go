<template>
  <article class="plugin-card page-card">
    <div class="plugin-card__head">
      <slot name="logo" />
      <div class="plugin-card__heading">
        <div class="plugin-card__title-row">
          <p class="plugin-card__title" :title="titleTooltip">{{ title }}</p>
          <slot name="badges" />
        </div>
        <p class="plugin-card__author">{{ author }}</p>
      </div>
      <slot name="control" />
    </div>
    <p class="plugin-card__desc">{{ description || "—" }}</p>
    <div v-if="$slots.meta" class="plugin-card__meta">
      <slot name="meta" />
    </div>
    <div class="plugin-card__actions">
      <v-spacer />
      <slot name="actions" />
    </div>
  </article>
</template>

<script setup lang="ts">
defineProps<{
  title: string;
  titleTooltip?: string;
  author?: string | null;
  description?: string | null;
}>();
</script>
