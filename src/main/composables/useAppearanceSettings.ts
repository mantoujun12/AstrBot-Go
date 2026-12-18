import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";
import { useTheme } from "vuetify";
import { isLanguagePreference } from "../i18n/locale";
import {
  saveLanguagePreference,
  saveReduceMotionPreference,
  saveThemePreference,
} from "../services/config";
import { useLauncherStore } from "../stores/launcher";
import { showErrorToast, showToast } from "../stores/toast";
import {
  applyThemeColors,
  clearStoredThemeColors,
  DEFAULT_THEME_COLORS,
  isHexColor,
  readStoredThemeColors,
  restoreThemeColors,
  storeThemeColors,
} from "../theme/customColors";
import type {
  AppConfig,
  LanguagePreference,
  ReduceMotionPreference,
  ThemePreference,
} from "../types/launcher";
import { readCachedLanguage } from "../utils/languageCache";
import { cacheTheme } from "../utils/themeCache";
import { useLanguage } from "./useLanguage";
import { setReduceMotionPreference } from "./useReduceMotion";
import { useWindowEffect } from "./useWindowEffect";

export function useAppearanceSettings() {
  const { t } = useI18n();
  const { refresh } = useLauncherStore();
  const theme = useTheme();
  const { apply: applyLanguage } = useLanguage();

  const themePreference = ref<ThemePreference>("system");
  const themeSaving = ref(false);
  const reduceMotionPreference = ref<ReduceMotionPreference>("system");
  const reduceMotionSaving = ref(false);
  const languagePreference = ref<LanguagePreference>(readCachedLanguage());
  const languageSaving = ref(false);

  const { effects, effect: windowEffect, loading: windowEffectLoading, changeEffect } = useWindowEffect();
  const windowEffectOptions = computed(() =>
    effects.value.map((value) => ({ value, title: t(`settings.appearance.windowEffects.${value}`) })),
  );

  async function changeWindowEffect(value: unknown): Promise<void> {
    try {
      await changeEffect(value);
    } catch {
      showToast(t("settings.appearance.windowEffects.applyFailed"), "error");
    }
  }

  const languageOptions = computed(() => [
    { value: "system", title: t("settings.appearance.followSystem") },
    { value: "zh-CN", title: "简体中文" },
    { value: "en-US", title: "English" },
    { value: "ru-RU", title: "Русский" },
    { value: "ja-JP", title: "日本語" },
  ]);

  async function changeTheme(value: unknown): Promise<void> {
    if (themeSaving.value) return;
    if (value !== "system" && value !== "light" && value !== "dark") return;
    if (value === themePreference.value) return;

    const previous = themePreference.value;
    themePreference.value = value;
    themeSaving.value = true;
    try {
      await saveThemePreference(value);
      cacheTheme(value);
      await refresh();
    } catch (cause) {
      themePreference.value = previous;
      showErrorToast(cause);
    } finally {
      themeSaving.value = false;
    }
  }

  async function changeReduceMotion(value: unknown): Promise<void> {
    if (reduceMotionSaving.value) return;
    if (value !== "system" && value !== "on" && value !== "off") return;
    if (value === reduceMotionPreference.value) return;

    const previous = reduceMotionPreference.value;
    reduceMotionPreference.value = value;
    setReduceMotionPreference(value);
    reduceMotionSaving.value = true;
    try {
      await saveReduceMotionPreference(value);
      await refresh();
    } catch (cause) {
      reduceMotionPreference.value = previous;
      setReduceMotionPreference(previous);
      showErrorToast(cause);
    } finally {
      reduceMotionSaving.value = false;
    }
  }

  async function changeLanguage(value: unknown): Promise<void> {
    if (languageSaving.value || !isLanguagePreference(value)) return;
    if (value === languagePreference.value) return;

    const previous = languagePreference.value;
    languagePreference.value = value;
    languageSaving.value = true;
    try {
      await saveLanguagePreference(value);
      applyLanguage(value);
      await refresh();
    } catch (cause) {
      languagePreference.value = previous;
      applyLanguage(previous);
      showErrorToast(cause);
    } finally {
      languageSaving.value = false;
    }
  }

  const storedCustomColors = readStoredThemeColors();
  const customPrimary = ref(
    storedCustomColors?.primary ?? DEFAULT_THEME_COLORS.primary,
  );
  const customSecondary = ref(
    storedCustomColors?.secondary ?? DEFAULT_THEME_COLORS.secondary,
  );
  const customColorsActive = ref(storedCustomColors !== null);

  function persistCustomColors(): void {
    const primary = customPrimary.value.trim();
    const secondary = customSecondary.value.trim();
    if (!isHexColor(primary) || !isHexColor(secondary)) return;

    applyThemeColors(theme, { primary, secondary });
    storeThemeColors({ primary, secondary });
    customColorsActive.value = true;
  }

  function setCustomPrimary(value: unknown): void {
    if (typeof value !== "string") return;
    customPrimary.value = value;
    persistCustomColors();
  }

  function setCustomSecondary(value: unknown): void {
    if (typeof value !== "string") return;
    customSecondary.value = value;
    persistCustomColors();
  }

  function resetCustomColors(): void {
    restoreThemeColors(theme);
    clearStoredThemeColors();
    customPrimary.value = DEFAULT_THEME_COLORS.primary;
    customSecondary.value = DEFAULT_THEME_COLORS.secondary;
    customColorsActive.value = false;
  }

  function syncAppearance(value: AppConfig): void {
    if (!themeSaving.value) {
      themePreference.value = value.theme_preference;
    }
    if (!reduceMotionSaving.value) {
      reduceMotionPreference.value = value.reduce_motion_preference;
    }
    if (!languageSaving.value) {
      languagePreference.value = value.language_preference;
    }
  }

  return {
    themePreference,
    themeSaving,
    reduceMotionPreference,
    reduceMotionSaving,
    languagePreference,
    languageSaving,
    languageOptions,
    windowEffect,
    windowEffectLoading,
    windowEffectOptions,
    changeWindowEffect,
    customPrimary,
    customSecondary,
    customColorsActive,
    changeTheme,
    changeReduceMotion,
    changeLanguage,
    setCustomPrimary,
    setCustomSecondary,
    resetCustomColors,
    syncAppearance,
  };
}
