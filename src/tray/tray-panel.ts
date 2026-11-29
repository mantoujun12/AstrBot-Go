import { createApp } from "vue";
import { createVuetify } from "vuetify";
import { aliases, mdi } from "vuetify/iconsets/mdi";
import { en, ja, ru, zhHans } from "vuetify/locale";
import "@fontsource-variable/outfit";
import "@mdi/font/css/materialdesignicons.css";
import "vuetify/styles";
import "../main/scss/_font.scss";
import "../main/scss/_radius-tokens.scss";
import "../main/scss/_overlays.scss";
import TrayPanel from "../main/components/tray/TrayPanel.vue";
import { i18n, initialLocale } from "../main/i18n";
import { applyThemeColors, readStoredThemeColors } from "../main/theme/customColors";
import { PurpleTheme } from "../main/theme/LightTheme";
import { PurpleThemeDark } from "../main/theme/DarkTheme";
import { readCachedTheme } from "../main/utils/themeCache";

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

createApp(TrayPanel).use(i18n).use(vuetify).mount("#tray-panel");
