import { ref, shallowRef } from "vue";
import type { LogEntry } from "../types/launcher";
import { toUserMessage } from "../services/errors";
import { listenLogEntry } from "../services/events";
import { getInstanceLogs } from "../services/logs";
import { mergeLogHistory } from "../utils/logHistory";

const MAX_ENTRIES = 2000;
const FLUSH_INTERVAL_MS = 80;
const BACKFILL_TAIL_LINES = 500;

const entries = shallowRef<LogEntry[]>([]);
const error = ref<string | null>(null);

let pending: LogEntry[] = [];
let flushTimer: number | null = null;
let initPromise: Promise<void> | null = null;
const backfilledSources = new Set<string>();

function flush(): void {
  flushTimer = null;
  if (pending.length === 0) {
    return;
  }

  const next = entries.value.concat(pending);
  pending = [];
  entries.value =
    next.length > MAX_ENTRIES ? next.slice(next.length - MAX_ENTRIES) : next;
}

function enqueue(entry: LogEntry): void {
  pending.push(entry);
  if (flushTimer === null) {
    flushTimer = window.setTimeout(flush, FLUSH_INTERVAL_MS);
  }
}

export function initLogStore(): Promise<void> {
  if (initPromise) {
    return initPromise;
  }

  initPromise = (async () => {
    await listenLogEntry(enqueue);
    error.value = null;
  })().catch((cause) => {
    error.value = toUserMessage(cause);
    initPromise = null;
  });

  return initPromise;
}

/**
 * Backfill persisted history for the given sources (`system` or instance
 * ids). Each source is fetched at most once per app run; failures stay
 * silent and are retried on the next view entry.
 */
export async function backfillLogs(sources: string[]): Promise<void> {
  const targets = sources.filter(
    (source) => source !== "" && !backfilledSources.has(source),
  );
  if (targets.length === 0) {
    return;
  }
  for (const source of targets) {
    backfilledSources.add(source);
  }

  try {
    const results = await Promise.all(
      targets.map((source) => getInstanceLogs(source, BACKFILL_TAIL_LINES)),
    );
    const history = results.flat();
    if (history.length === 0) {
      return;
    }
    // Flush pending live entries first so the merge dedupe baseline is
    // complete; entries arriving after this point are newer and append
    // normally through the flush timer.
    if (flushTimer !== null) {
      window.clearTimeout(flushTimer);
    }
    flush();
    entries.value = mergeLogHistory(entries.value, history, MAX_ENTRIES);
  } catch {
    for (const source of targets) {
      backfilledSources.delete(source);
    }
  }
}

export function clearLogs(): void {
  pending = [];
  entries.value = [];
}

export function useLogStore() {
  return {
    entries,
    error,
    clearLogs,
    backfillLogs,
    init: initLogStore,
  };
}
