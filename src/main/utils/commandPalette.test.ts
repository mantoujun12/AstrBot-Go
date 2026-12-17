import { describe, expect, it } from "vitest";

import type { InstanceStatus } from "../types/launcher";
import {
  buildCommandPaletteEntries,
  filterCommandPaletteEntries,
  groupCommandPaletteEntries,
  type CommandPaletteEntry,
  type CommandPaletteTranslate,
} from "./commandPalette";

const t: CommandPaletteTranslate = (key, args) =>
  args?.name !== undefined ? `${key} ${args.name}` : key;

function makeInstance(overrides: Partial<InstanceStatus> = {}): InstanceStatus {
  return {
    id: "inst-1",
    name: "My Bot",
    state: "stopped",
    port: 6185,
    version: "v4.0.0",
    dashboard_enabled: true,
    dashboard_credentials_configured: true,
    pid_tracker_not_available: false,
    configured_host: "127.0.0.1",
    configured_port: 6185,
    check_update_enabled: true,
    auto_restart_enabled: false,
    auto_restart_max_retries: 0,
    auto_restart_notify: false,
    last_exit_reason: "",
    restart_attempts: 0,
    restarts_completed: 0,
    started_at_ms: null,
    ...overrides,
  };
}

function makeEntry(overrides: Partial<CommandPaletteEntry> = {}): CommandPaletteEntry {
  return {
    id: "entry",
    group: "pages",
    icon: "mdi-home-outline",
    title: "Overview",
    subtitle: "",
    keywords: "overview",
    action: { kind: "navigate", to: "/" },
    ...overrides,
  };
}

describe("buildCommandPaletteEntries", () => {
  it("returns no entries when the palette is disabled", () => {
    const entries = buildCommandPaletteEntries(
      { enabled: false, instances: [makeInstance()] },
      t,
    );
    expect(entries).toEqual([]);
  });

  it("lists pages and settings sections even without instances", () => {
    const entries = buildCommandPaletteEntries(
      { enabled: true, instances: [] },
      t,
    );
    expect(entries).toHaveLength(15);
    expect(entries[0]?.id).toBe("page:overview");
    expect(entries.find((entry) => entry.id === "page:chat")?.action).toEqual({
      kind: "openChatWindow",
    });
    expect(
      entries.find((entry) => entry.id === "settings:network")?.action,
    ).toEqual({ kind: "navigate", to: "/settings?section=network" });
  });

  it("offers start and backup for a stopped instance", () => {
    const entries = buildCommandPaletteEntries(
      { enabled: true, instances: [makeInstance({ state: "stopped" })] },
      t,
    );
    const ids = entries
      .filter((entry) => entry.group === "instances")
      .map((entry) => entry.id);
    expect(ids).toEqual([
      "instance:inst-1:open",
      "instance:inst-1:start",
      "instance:inst-1:backup",
    ]);
  });

  it("offers stop and restart for a running instance", () => {
    const entries = buildCommandPaletteEntries(
      { enabled: true, instances: [makeInstance({ state: "running" })] },
      t,
    );
    const instanceEntries = entries.filter(
      (entry) => entry.group === "instances",
    );
    expect(instanceEntries.map((entry) => entry.id)).toEqual([
      "instance:inst-1:open",
      "instance:inst-1:stop",
      "instance:inst-1:restart",
    ]);
    expect(instanceEntries[0]?.subtitle).toBe("common.instanceState.running");
    expect(instanceEntries[1]?.action).toEqual({
      kind: "stopInstance",
      instanceId: "inst-1",
    });
  });

  it("offers only the tab action while an instance is transitioning", () => {
    for (const state of ["starting", "stopping"] as const) {
      const entries = buildCommandPaletteEntries(
        { enabled: true, instances: [makeInstance({ state })] },
        t,
      );
      const ids = entries
        .filter((entry) => entry.group === "instances")
        .map((entry) => entry.id);
      expect(ids).toEqual(["instance:inst-1:open"]);
    }
  });

  it("resolves titles with the instance name", () => {
    const entries = buildCommandPaletteEntries(
      { enabled: true, instances: [makeInstance()] },
      t,
    );
    const start = entries.find((entry) => entry.id === "instance:inst-1:start");
    expect(start?.title).toBe("commandPalette.instances.start My Bot");
    expect(start?.subtitle).toBe("common.instanceState.stopped");
  });
});

describe("filterCommandPaletteEntries", () => {
  const entries: CommandPaletteEntry[] = [
    makeEntry({ id: "a", title: "启动 My Bot", subtitle: "已停止", keywords: "start" }),
    makeEntry({ id: "b", title: "Network", subtitle: "", keywords: "network" }),
  ];

  it("returns every entry for an empty query", () => {
    expect(filterCommandPaletteEntries(entries, "")).toHaveLength(2);
    expect(filterCommandPaletteEntries(entries, "   ")).toHaveLength(2);
  });

  it("matches the title case-insensitively", () => {
    expect(
      filterCommandPaletteEntries(entries, "my bot").map((entry) => entry.id),
    ).toEqual(["a"]);
  });

  it("matches the subtitle", () => {
    expect(
      filterCommandPaletteEntries(entries, "已停").map((entry) => entry.id),
    ).toEqual(["a"]);
  });

  it("matches keywords the title and subtitle do not contain", () => {
    expect(
      filterCommandPaletteEntries(entries, "START").map((entry) => entry.id),
    ).toEqual(["a"]);
  });

  it("returns nothing when no entry matches", () => {
    expect(filterCommandPaletteEntries(entries, "zzz")).toEqual([]);
  });
});

describe("groupCommandPaletteEntries", () => {
  it("groups entries in pages, settings, instances order", () => {
    const entries = buildCommandPaletteEntries(
      { enabled: true, instances: [makeInstance()] },
      t,
    );
    const groups = groupCommandPaletteEntries(entries);
    expect(groups.map((group) => group.id)).toEqual([
      "pages",
      "settings",
      "instances",
    ]);
    expect(groups[2]?.entries[0]?.id).toBe("instance:inst-1:open");
  });

  it("skips groups left empty by filtering", () => {
    const groups = groupCommandPaletteEntries([
      makeEntry({ id: "a", group: "pages" }),
      makeEntry({ id: "b", group: "instances" }),
    ]);
    expect(groups.map((group) => group.id)).toEqual(["pages", "instances"]);
  });
});
