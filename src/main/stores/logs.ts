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
const backfillLoading = ref(false);
const backfillError = ref<string | null>(null);

let pending: LogEntry[] = [];
let flushTimer: number | null = null;
let initPromise: Promise<void> | null = null;
let backfillGeneration = 0;
const backfilledSources = new Set<string>();
const backfillRequests = new Map<string, Promise<LogEntry[]>>();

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

function resetLogState(): void {
  if (flushTimer !== null) {
    window.clearTimeout(flushTimer);
    flushTimer = null;
  }
  pending = [];
  backfillGeneration += 1;
  error.value = null;
  backfillLoading.value = false;
  backfillError.value = null;
  backfilledSources.clear();
  backfillRequests.clear();
  entries.value = [];
}

function initLogStore(): Promise<void> {
  if (initPromise) {
    return initPromise;
  }

  resetLogState();
  initPromise = (async () => {
    await listenLogEntry(enqueue);
    error.value = null;
  })().catch((cause) => {
    error.value = toUserMessage(cause);
    initPromise = null;
  });

  return initPromise;
}

function fetchBackfill(source: string): Promise<LogEntry[]> {
  const existing = backfillRequests.get(source);
  if (existing) {
    return existing;
  }

  const request = getInstanceLogs(source, BACKFILL_TAIL_LINES)
    .then((history) => {
      backfilledSources.add(source);
      return history;
    })
    .finally(() => {
      backfillRequests.delete(source);
    });
  backfillRequests.set(source, request);
  return request;
}

/**
 * Backfill persisted history for the given sources (`system` or instance
 * ids). Each source is fetched at most once per app run; failures remain
 * retryable on the next view entry.
 */
export async function backfillLogs(sources: string[]): Promise<void> {
  const generation = ++backfillGeneration;
  const targets = sources.filter(
    (source) => source !== "" && !backfilledSources.has(source),
  );
  backfillError.value = null;
  if (targets.length === 0) {
    backfillLoading.value = false;
    return;
  }
  backfillLoading.value = true;

  try {
    const results = await Promise.all(targets.map(fetchBackfill));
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
  } catch (cause) {
    if (generation === backfillGeneration) {
      backfillError.value = toUserMessage(cause);
    }
  } finally {
    if (generation === backfillGeneration) {
      backfillLoading.value = false;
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
    backfillLoading,
    backfillError,
    clearLogs,
    backfillLogs,
    init: initLogStore,
  };
}
