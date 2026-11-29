import { SETTINGS_SECTIONS } from "../constants/settingsSections";
import type { InstanceStatus } from "../types/launcher";

/**
 * Command palette item registry. Pure and locale-agnostic: the caller passes
 * the active translator, so entries carry resolved strings ready for both
 * display and query filtering.
 */
export type CommandPaletteTranslate = (
  key: string,
  args?: Record<string, string>,
) => string;

export type CommandPaletteGroupId = "pages" | "settings" | "instances";

export type CommandPaletteAction =
  | { kind: "navigate"; to: string }
  | { kind: "openChatWindow" }
  | { kind: "openInstanceTab"; instanceId: string }
  | { kind: "startInstance"; instanceId: string }
  | { kind: "stopInstance"; instanceId: string }
  | { kind: "restartInstance"; instanceId: string }
  | { kind: "backupInstance"; instanceId: string };

export interface CommandPaletteEntry {
  id: string;
  group: CommandPaletteGroupId;
  icon: string;
  title: string;
  subtitle: string;
  /** Extra lowercase match text (route names, action kinds) for filtering. */
  keywords: string;
  action: CommandPaletteAction;
}

export interface CommandPaletteGroup {
  id: CommandPaletteGroupId;
  labelKey: string;
  entries: CommandPaletteEntry[];
}

export interface CommandPaletteSource {
  /** Mirrors the opt-in config flag; a disabled palette has no entries. */
  enabled: boolean;
  instances: readonly InstanceStatus[];
}

interface PageDefinition {
  name: string;
  icon: string;
  labelKey: string;
  action: CommandPaletteAction;
}

// Icons mirror the sidebar's lucide set with their Material Design
// equivalents, so palette entries read like the navigation they jump to.
const PAGES: readonly PageDefinition[] = [
  { name: "overview", icon: "mdi-home-outline", labelKey: "shell.nav.overview", action: { kind: "navigate", to: "/" } },
  { name: "chat", icon: "mdi-message-outline", labelKey: "shell.nav.chat", action: { kind: "openChatWindow" } },
  { name: "instances", icon: "mdi-server", labelKey: "shell.nav.instances", action: { kind: "navigate", to: "/instances" } },
  { name: "versions", icon: "mdi-tag-multiple-outline", labelKey: "shell.nav.versions", action: { kind: "navigate", to: "/versions" } },
  { name: "backups", icon: "mdi-archive-outline", labelKey: "shell.nav.backups", action: { kind: "navigate", to: "/backups" } },
  { name: "tasks", icon: "mdi-clipboard-check-outline", labelKey: "shell.nav.tasks", action: { kind: "navigate", to: "/tasks" } },
  { name: "logs", icon: "mdi-file-document-outline", labelKey: "shell.nav.logs", action: { kind: "navigate", to: "/logs" } },
  { name: "extensions", icon: "mdi-puzzle-outline", labelKey: "shell.nav.extensions", action: { kind: "navigate", to: "/extensions" } },
  { name: "settings", icon: "mdi-cog-outline", labelKey: "shell.nav.settings", action: { kind: "navigate", to: "/settings" } },
];

function pageEntries(t: CommandPaletteTranslate): CommandPaletteEntry[] {
  return PAGES.map((page) => ({
    id: `page:${page.name}`,
    group: "pages",
    icon: page.icon,
    title: t(page.labelKey),
    subtitle: "",
    keywords: page.name,
    action: page.action,
  }));
}

function settingsEntries(t: CommandPaletteTranslate): CommandPaletteEntry[] {
  return SETTINGS_SECTIONS.map((section) => ({
    id: `settings:${section.id}`,
    group: "settings",
    icon: section.icon,
    title: t(section.labelKey),
    subtitle: "",
    keywords: section.id,
    action: { kind: "navigate", to: `/settings?section=${section.id}` },
  }));
}

function instanceEntry(
  instance: InstanceStatus,
  t: CommandPaletteTranslate,
  kind: "open" | "start" | "stop" | "restart" | "backup",
  icon: string,
  action: CommandPaletteAction,
): CommandPaletteEntry {
  return {
    id: `instance:${instance.id}:${kind}`,
    group: "instances",
    icon,
    title: t(`commandPalette.instances.${kind}`, { name: instance.name }),
    subtitle: t(`common.instanceState.${instance.state}`),
    keywords: kind,
    action,
  };
}

/**
 * Instance actions mirror the Instances page: open tab for every instance,
 * start and backup only while stopped, stop and restart only while running
 * (transitional states offer no actions there either).
 */
function instanceEntries(
  instances: readonly InstanceStatus[],
  t: CommandPaletteTranslate,
): CommandPaletteEntry[] {
  const entries: CommandPaletteEntry[] = [];
  for (const instance of instances) {
    entries.push(
      instanceEntry(instance, t, "open", "mdi-tab-plus", {
        kind: "openInstanceTab",
        instanceId: instance.id,
      }),
    );
    if (instance.state === "stopped") {
      entries.push(
        instanceEntry(instance, t, "start", "mdi-play", {
          kind: "startInstance",
          instanceId: instance.id,
        }),
        instanceEntry(instance, t, "backup", "mdi-archive-arrow-down-outline", {
          kind: "backupInstance",
          instanceId: instance.id,
        }),
      );
    } else if (instance.state === "running") {
      entries.push(
        instanceEntry(instance, t, "stop", "mdi-stop", {
          kind: "stopInstance",
          instanceId: instance.id,
        }),
        instanceEntry(instance, t, "restart", "mdi-restart", {
          kind: "restartInstance",
          instanceId: instance.id,
        }),
      );
    }
  }
  return entries;
}

export function buildCommandPaletteEntries(
  source: CommandPaletteSource,
  t: CommandPaletteTranslate,
): CommandPaletteEntry[] {
  if (!source.enabled) {
    return [];
  }
  return [
    ...pageEntries(t),
    ...settingsEntries(t),
    ...instanceEntries(source.instances, t),
  ];
}

export function filterCommandPaletteEntries(
  entries: readonly CommandPaletteEntry[],
  query: string,
): CommandPaletteEntry[] {
  const normalized = query.trim().toLowerCase();
  if (normalized === "") {
    return [...entries];
  }
  return entries.filter(
    (entry) =>
      entry.title.toLowerCase().includes(normalized) ||
      entry.subtitle.toLowerCase().includes(normalized) ||
      entry.keywords.includes(normalized),
  );
}

const GROUP_ORDER: readonly CommandPaletteGroupId[] = [
  "pages",
  "settings",
  "instances",
];

const GROUP_LABEL_KEYS: Record<CommandPaletteGroupId, string> = {
  pages: "commandPalette.groups.pages",
  settings: "commandPalette.groups.settings",
  instances: "commandPalette.groups.instances",
};

export function groupCommandPaletteEntries(
  entries: readonly CommandPaletteEntry[],
): CommandPaletteGroup[] {
  const groups: CommandPaletteGroup[] = [];
  for (const id of GROUP_ORDER) {
    const groupEntries = entries.filter((entry) => entry.group === id);
    if (groupEntries.length > 0) {
      groups.push({ id, labelKey: GROUP_LABEL_KEYS[id], entries: groupEntries });
    }
  }
  return groups;
}
