import type { LogEntry } from "../types/launcher";

function timestampMs(entry: LogEntry): number {
  const parsed = Date.parse(entry.timestamp);
  return Number.isNaN(parsed) ? 0 : parsed;
}

/**
 * Merge persisted history into the live log ring.
 *
 * Only history entries older than the oldest live entry of the same source
 * are kept: lines that arrived live were persisted in parallel, so anything
 * newer would appear twice. The result is sorted by timestamp (stable) and
 * capped to `maxEntries`, keeping the newest entries.
 */
export function mergeLogHistory(
  live: LogEntry[],
  history: LogEntry[],
  maxEntries: number,
): LogEntry[] {
  if (history.length === 0) {
    return live;
  }

  const oldestLiveBySource = new Map<string, number>();
  for (const entry of live) {
    const timestamp = timestampMs(entry);
    const current = oldestLiveBySource.get(entry.source);
    if (current === undefined || timestamp < current) {
      oldestLiveBySource.set(entry.source, timestamp);
    }
  }

  const fresh = history.filter((entry) => {
    const oldest = oldestLiveBySource.get(entry.source);
    return oldest === undefined || timestampMs(entry) < oldest;
  });
  if (fresh.length === 0) {
    return live;
  }

  const merged = live.concat(fresh);
  merged.sort((a, b) => timestampMs(a) - timestampMs(b));
  return merged.length > maxEntries
    ? merged.slice(merged.length - maxEntries)
    : merged;
}

// In-source tests, stripped from the production bundle by the
// `import.meta.vitest` define in vite.config.ts.
if (import.meta.vitest) {
  const { describe, expect, it } = import.meta.vitest;

  function entry(source: string, timestamp: string, message: string): LogEntry {
    return { source, level: "info", message, timestamp };
  }

  describe("mergeLogHistory", () => {
    it("returns live entries unchanged when history is empty", () => {
      const live = [entry("a", "2026-11-28T10:00:00+08:00", "live")];
      expect(mergeLogHistory(live, [], 10)).toBe(live);
    });

    it("keeps only history older than the oldest live entry per source", () => {
      const live = [
        entry("a", "2026-11-28T10:05:00+08:00", "live-a"),
        entry("b", "2026-11-28T10:01:00+08:00", "live-b"),
      ];
      const history = [
        entry("a", "2026-11-28T10:00:00+08:00", "old-a"),
        entry("a", "2026-11-28T10:06:00+08:00", "dup-a"),
        entry("b", "2026-11-28T10:01:00+08:00", "dup-b"),
        entry("c", "2026-11-28T10:07:00+08:00", "old-c"),
      ];
      const merged = mergeLogHistory(live, history, 10);
      expect(merged.map((item) => item.message)).toEqual([
        "old-a",
        "live-b",
        "live-a",
        "old-c",
      ]);
    });

    it("keeps all history for sources without live entries", () => {
      const history = [
        entry("a", "2026-11-28T10:00:00+08:00", "one"),
        entry("a", "2026-11-28T10:01:00+08:00", "two"),
      ];
      const merged = mergeLogHistory([], history, 10);
      expect(merged.map((item) => item.message)).toEqual(["one", "two"]);
    });

    it("caps the merged list keeping the newest entries", () => {
      const history = [
        entry("a", "2026-11-28T10:00:00+08:00", "one"),
        entry("a", "2026-11-28T10:01:00+08:00", "two"),
        entry("a", "2026-11-28T10:02:00+08:00", "three"),
      ];
      const merged = mergeLogHistory([], history, 2);
      expect(merged.map((item) => item.message)).toEqual(["two", "three"]);
    });
  });
}