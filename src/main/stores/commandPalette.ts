import { computed, ref } from "vue";

import { useLauncherStore } from "./launcher";

/**
 * Open state of the opt-in command palette. Module-level so the keyboard
 * shortcut handler (`useTabShortcuts`) and the palette component share one
 * source of truth without prop drilling.
 */
const open = ref(false);
/** Set on the first successful toggle so App.vue can lazy-mount the palette. */
const mounted = ref(false);

export function useCommandPaletteStore() {
  const { config } = useLauncherStore();
  const enabled = computed(
    () => config.value?.command_palette_enabled === true,
  );

  function toggle(): void {
    if (!enabled.value) {
      return;
    }
    if (open.value) {
      open.value = false;
      return;
    }
    mounted.value = true;
    open.value = true;
  }

  function close(): void {
    open.value = false;
  }

  return { open, mounted, enabled, toggle, close };
}
