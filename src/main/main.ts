import { createApp, nextTick } from "vue";
import { createVuetify } from "vuetify";
import { aliases, mdi } from "vuetify/iconsets/mdi";
import { en, ja, ru, zhHans } from "vuetify/locale";
import "@fontsource-variable/outfit";
import "@mdi/font/css/materialdesignicons.css";
import "vuetify/styles";
import "./scss/style.scss";
import "./styles/pages.css";
import "./styles/controls.css";
import "./styles/plugin-cards.css";
import "./styles/platform-effects.css";
import App from "./App.vue";
import { i18n, initialLocale } from "./i18n";
import { PurpleTheme } from "./theme/LightTheme";
import { PurpleThemeDark } from "./theme/DarkTheme";
import { router } from "./router";
import { applyThemeColors, readStoredThemeColors } from "./theme/customColors";
import { readCachedTheme } from "./utils/themeCache";
import { notifyMainWindowReady } from "./services/windowControls";
import {
  applyDesktopPlatformAttributes,
  detectDesktopPlatform,
} from "./services/platform";

// Set synchronously before createApp so the first paint already has the
// platform effects and desktop platform attributes applied.
applyDesktopPlatformAttributes(detectDesktopPlatform());

document.documentElement.lang = initialLocale;

const vuetify = createVuetify({
  icons: {
    defaultSet: "mdi",
    aliases,
    sets: {
      mdi,
    },
  },
  locale: {
    locale: initialLocale,
    fallback: "zh-CN",
    messages: {
      "zh-CN": zhHans,
      "en-US": en,
      "ru-RU": ru,
      "ja-JP": ja,
    },
  },
  theme: {
    defaultTheme: readCachedTheme(),
    themes: {
      light: PurpleTheme,
      dark: PurpleThemeDark,
    },
  },
});

const storedThemeColors = readStoredThemeColors();
if (storedThemeColors) {
  applyThemeColors(vuetify.theme, storedThemeColors);
}

createApp(App).use(i18n).use(vuetify).use(router).mount("#app");

void revealMainWindowAfterFirstPaint();

async function revealMainWindowAfterFirstPaint(): Promise<void> {
  // Only the launcher window announces itself; the chat window reuses this
  // entry and must not reveal the main window when it mounts.
  let label = "main";
  const hash = window.location.hash;
  if (hash.startsWith("#/chat")) {
    label = "chat";
  } else if (hash.startsWith("#/tray-panel")) {
    label = "tray-panel";
  }
  if (label !== "main") {
    return;
  }

  await nextTick();
  await new Promise<void>((resolve) => {
    requestAnimationFrame(() => {
      requestAnimationFrame(() => resolve());
    });
  });

  try {
    await notifyMainWindowReady();
  } catch (error: unknown) {
    console.error("通知主窗口就绪失败：", error);
  }
}
