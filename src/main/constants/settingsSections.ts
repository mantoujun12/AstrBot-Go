/**
 * Settings page sections, shared between the settings view (local navigation)
 * and deep links such as `/settings?section=network` used by the command
 * palette.
 */
export type SettingsSection =
  | "general"
  | "appearance"
  | "instances"
  | "network"
  | "data"
  | "about";

export interface SettingsSectionItem {
  id: SettingsSection;
  labelKey: string;
  icon: string;
}

export const SETTINGS_SECTIONS: readonly SettingsSectionItem[] = [
  {
    id: "general",
    labelKey: "settings.nav.general",
    icon: "mdi-tune-variant",
  },
  {
    id: "appearance",
    labelKey: "settings.nav.appearance",
    icon: "mdi-palette-outline",
  },
  {
    id: "instances",
    labelKey: "settings.nav.instances",
    icon: "mdi-monitor-multiple",
  },
  {
    id: "network",
    labelKey: "settings.nav.network",
    icon: "mdi-lan-connect",
  },
  {
    id: "data",
    labelKey: "settings.nav.data",
    icon: "mdi-tools",
  },
  {
    id: "about",
    labelKey: "settings.nav.about",
    icon: "mdi-information-outline",
  },
];

/**
 * Parses the `section` route query value. Router query values can be strings,
 * arrays, or nullish; anything that is not a known section id yields `null`
 * so callers keep their local fallback.
 */
export function settingsSectionFromQuery(value: unknown): SettingsSection | null {
  const raw = Array.isArray(value) ? value[0] : value;
  if (typeof raw !== "string") {
    return null;
  }
  const match = SETTINGS_SECTIONS.find((section) => section.id === raw);
  return match ? match.id : null;
}
