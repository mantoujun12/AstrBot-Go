<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { useWindowControls } from "../composables/useWindowControls";
import TitleBarTabs from "./TitleBarTabs.vue";

const { t } = useI18n();

// macOS keeps its native traffic lights, so the custom controls are hidden and
// the title bar reserves room for them.
const {
  isMac,
  isMaximized,
  minimize,
  toggleMaximize,
  close,
} = useWindowControls();
</script>

<template>
  <!-- Teleported to `body`: both `.launcher-shell` (isolation) and Vuetify's
       `.v-application__wrap` (backface-visibility) create stacking contexts
       that would trap the titlebar below the overlay scrim (z 2400+). As a
       body-level sibling it genuinely sits above the overlay stack, so the
       window controls stay usable while dialogs are open. -->
  <Teleport to="body">
    <header
      class="app-titlebar"
      :class="{ 'app-titlebar--mac': isMac }"
      :aria-label="t('shell.titleBar.label')"
    >
      <TitleBarTabs />
      <div
        class="app-titlebar__drag"
        aria-hidden="true"
        style="--wails-draggable: drag"
      ></div>
      <div v-if="!isMac" class="app-titlebar__controls">
        <button
          id="decorum-tb-minimize"
          class="decorum-tb-btn app-titlebar__control app-titlebar__control--minimize"
          type="button"
          :aria-label="t('shell.titleBar.minimize')"
          @click="minimize"
        >
          <span class="app-titlebar__glyph" aria-hidden="true">&#xE921;</span>
        </button>
        <button
          id="decorum-tb-maximize"
          class="decorum-tb-btn app-titlebar__control app-titlebar__control--maximize"
          type="button"
          :aria-label="
            isMaximized
              ? t('shell.titleBar.restore')
              : t('shell.titleBar.maximize')
          "
          @click="toggleMaximize"
        >
          <span class="app-titlebar__glyph" aria-hidden="true">
            {{ isMaximized ? "\uE923" : "\uE922" }}
          </span>
        </button>
        <button
          id="decorum-tb-close"
          class="decorum-tb-btn app-titlebar__control app-titlebar__control--close"
          type="button"
          :aria-label="t('shell.titleBar.close')"
          @click="close"
        >
          <span class="app-titlebar__glyph" aria-hidden="true">&#xE8BB;</span>
        </button>
      </div>
    </header>
  </Teleport>
</template>

<style scoped>
/* Stays above the Vuetify overlay stack (dialogs start at z-index 2400 and
   increment by 10 per nested overlay) so the window controls are never
   swallowed by a scrim. Requires AppTitleBar to be mounted outside the
   isolated `.launcher-shell` stacking context. */
.app-titlebar {
  position: fixed;
  inset: 0 0 auto;
  z-index: var(--launcher-titlebar-z-index, 3000);
  display: flex;
  align-items: stretch;
  width: 100%;
  height: var(--launcher-titlebar-height, 40px);
  color: rgba(var(--v-theme-on-surface), 0.78);
  /* The `.launcher-shell` base already paints the shared chrome tint; an
     extra layer here would double-stack the alpha and hide the Mica tint. */
  background: transparent;
  transition: background-color 160ms ease;
  border-bottom: 0;
  user-select: none;
}

.app-titlebar--mac {
  padding-inline-start: 80px;
}

.app-titlebar__drag {
  flex: 1 1 48px;
  min-width: 48px;
  --wails-non-client-region: caption;
}

.app-titlebar__control--minimize {
  --wails-non-client-region: minimize;
}

.app-titlebar__control--maximize {
  --wails-non-client-region: maximize;
}

.app-titlebar__control--close {
  --wails-non-client-region: close;
}

.app-titlebar__controls {
  display: flex;
  flex: 0 0 auto;
  align-self: stretch;
}

.app-titlebar__control {
  display: flex;
  width: 46px;
  height: 100%;
  flex: 0 0 46px;
  align-items: center;
  justify-content: center;
  padding: 0;
  color: rgba(var(--v-theme-on-surface), 0.78);
  background: transparent;
  border: 0;
  border-radius: 0;
  outline: none;
  cursor: default;
  transition:
    background-color 100ms ease,
    color 100ms ease;
}

.app-titlebar__glyph {
  font-family: "Segoe Fluent Icons", "Segoe MDL2 Assets", sans-serif;
  font-size: 10px;
  font-weight: 400;
  line-height: 1;
  -webkit-font-smoothing: antialiased;
  text-rendering: optimizeLegibility;
}

.app-titlebar__control:hover {
  color: rgb(var(--v-theme-on-surface));
  background: rgba(var(--v-theme-on-surface), 0.08);
}

.app-titlebar__control:active {
  background: rgba(var(--v-theme-on-surface), 0.12);
}

.app-titlebar__control--close:hover,
.app-titlebar__control--close:active {
  color: #fff;
  background: #c42b1c;
}

.app-titlebar__control:focus-visible {
  outline: 2px solid rgb(var(--v-theme-primary));
  outline-offset: -3px;
}
</style>

<style>
/* Not inside the scoped block: the scoped compiler mangles `:global()` wrapping
   a `:has()` with nested parens and drops the `.app-titlebar` compound selector.

   Two opaque-chrome cases, both matched from `body` because the title bar is
   teleported there and outside `.launcher-shell`:
   - a scrimmed overlay is active: the scrim (z-index 2400+, also teleported to
     body) sits under the title bar and would dim the strip through a
     transparent base; opaque keeps the bar at normal brightness (native modal
     style: content dims, title bar chrome stays);
   - the temporary (narrow-window) sidebar drawer is open: it paints the same
     opaque `--launcher-chrome-bg`, so a transparent Mica bar next to it looks
     like a seam. Only `--temporary --active` matches; a permanent drawer is
     always active and must not lock the bar opaque.
   `background-color` (not the `background` shorthand) so the transition in the
   scoped block animates instead of snapping. */
body:has(.v-overlay--active .v-overlay__scrim) .app-titlebar,
body:has(.v-navigation-drawer--temporary.v-navigation-drawer--active) .app-titlebar {
  background-color: rgb(var(--launcher-chrome-bg));
}
</style>
