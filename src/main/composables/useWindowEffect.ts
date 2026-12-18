import { readonly, ref } from "vue";
import {
  availableWindowEffects,
  isWindowEffect,
  setWindowEffect,
  type WindowEffect,
} from "../services/nativeWindow";

const storageKey = "astrbot-window-effect";
const effects = ref<WindowEffect[]>(["solid"]);
const effect = ref<WindowEffect>("solid");
const loading = ref(true);

function paintEffect(value: WindowEffect): void {
  document.documentElement.dataset.windowEffect = value;
  effect.value = value;
}

async function applyEffect(value: WindowEffect): Promise<void> {
  // Mask the native window before disabling its material.
  if (value === "solid") paintEffect("solid");
  try {
    await setWindowEffect(value);
    paintEffect(value);
  } catch (error) {
    paintEffect("solid");
    throw error;
  }
}

export async function initWindowEffect(): Promise<void> {
  try {
    effects.value = await availableWindowEffects();
    const saved = localStorage.getItem(storageKey);
    if (
      isWindowEffect(saved) && saved !== "solid" && effects.value.includes(saved)
    ) {
      await applyEffect(saved);
    }
  } catch {
    // If a saved material is temporarily unavailable, keep the launcher opaque.
  } finally {
    loading.value = false;
  }
}

export function useWindowEffect() {
  async function changeEffect(value: unknown): Promise<void> {
    if (
      loading.value || !isWindowEffect(value) ||
      !effects.value.includes(value) || value === effect.value
    ) return;

    loading.value = true;
    try {
      await applyEffect(value);
      localStorage.setItem(storageKey, value);
    } finally {
      loading.value = false;
    }
  }

  return {
    effects: readonly(effects),
    effect: readonly(effect),
    loading: readonly(loading),
    changeEffect,
  };
}
