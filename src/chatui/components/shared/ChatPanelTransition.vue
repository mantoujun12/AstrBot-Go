<!-- Ported from AstrBot dashboard (MIT, CodedThemes); see src/chatui/LICENSE. -->
<template>
  <Transition name="chat-panel">
    <slot />
  </Transition>
</template>

<script setup lang="ts">
import "./chatPanelTransition.css";
</script>
