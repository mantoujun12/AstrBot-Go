// Ported from AstrBot dashboard (MIT, CodedThemes); see src/chatui/LICENSE.
import { computed, onBeforeUnmount, provide, reactive, ref, type Ref } from "vue";
import { chatApi, fileApi } from "@/api/v1";
import { useI18n } from "@/i18n/composables";
// Island glue: the upstream SSE fetch transport is replaced by our typed
// Tauri command; the accumulation and rendering pipeline is unchanged.
import {
  createButtonInteractionMessage,
  resumeChatRun,
  sendChatMessage,
  type ChatOutgoingPart,
  type ChatSendInput,
  type ChatStreamEvent,
} from "../../main/services/chat";
import { getChatInstance } from "@/api/adapter";
import type { Session } from "@/composables/useSessions";

import { streamViewAction, viewActionKey } from "@/utils/chatViews";

export type TransportMode = "sse" | "websocket";

export function buildChatRequestFlags(
  enableStreaming = true,
  enableReasoning = true,
) {
  return {
    enable_inline_genui: true,
    enable_default_system_prompt: true,
    enable_streaming: enableStreaming,
    enable_reasoning: enableReasoning,
  };
}

export interface MessagePart {
  view_metadata?: {
    name: string;
    title: string;
    description: string;
    i18n?: Record<string, unknown>;
  };
  type: string;
  text?: string;
  code?: string;
  message?: string;
  think?: string;
  message_id?: string | number;
  selected_text?: string;
  embedded_url?: string;
  embedded_file?: { url?: string; filename?: string; attachment_id?: string };
  attachment_id?: string;
  filename?: string;
  stored_filename?: string;
  tool_calls?: ToolCall[];
  [key: string]: unknown;
}

export interface ToolCall {
  id?: string;
  name?: string;
  arguments?: unknown;
  result?: unknown;
  ts?: number;
  finished_ts?: number;
  [key: string]: unknown;
}

export interface ChatContent {
  type: "user" | "bot" | string;
  message: MessagePart[];
  reasoning?: string;
  isLoading?: boolean;
  agentStats?: Record<string, unknown>;
  refs?: unknown;
}

export interface MessageDisplayBlock {
  kind: "thinking" | "content";
  parts: MessagePart[];
}

export interface ChatRecord {
  id?: string | number;
  content: ChatContent;
  created_at?: string;
  sender_id?: string;
  sender_name?: string;
  turn_id?: string | null;
  context_event_id?: string | null;
  can_fork?: boolean;
  can_edit?: boolean;
  can_retry?: boolean;
  fork_unavailable_reason?: string | null;
  edit_unavailable_reason?: string | null;
  retry_unavailable_reason?: string | null;
  threads?: ChatThread[];
}

export interface HistoryPaginationState {
  page: number;
  page_size: number;
  total: number;
  has_more: boolean;
  loading: boolean;
  error?: string;
}

export interface ChatThread {
  thread_id: string;
  parent_session_id: string;
  parent_message_id: number;
  base_event_id: string;
  selected_text: string;
  created_at?: string;
  updated_at?: string;
}

export interface ChatSessionProject {
  project_id: string;
  title: string;
  emoji?: string;
}

/** History record content as the dashboard sends it: the normalizer copies
 * fields without validating them, so each keeps the shape it is read as. */
export interface HistoryRecordContent {
  type?: string;
  message?: unknown;
  reasoning?: string;
  agentStats?: Record<string, unknown>;
  agent_stats?: Record<string, unknown>;
  refs?: unknown;
}

/** Raw history record; unknown fields pass through the spread unchanged. */
export interface HistoryRecord {
  content?: HistoryRecordContent;
  [key: string]: unknown;
}

/** Narrowed view of the session history payload; fields the code coerces
 * with Number()/Boolean() deliberately stay `unknown`. */
interface SessionHistoryPayload {
  history?: unknown[];
  threads?: ChatThread[];
  project?: unknown;
  session?: Session;
  page?: unknown;
  page_size?: unknown;
  total?: unknown;
  has_more?: unknown;
  active_runs?: unknown;
}

/** Stream frame as the accumulator reads it: tag fields are matched against
 * string constants, and `data` is either an object payload or plain text. */
export interface StreamFrame {
  ct?: unknown;
  type?: string;
  t?: string;
  chain_type?: string;
  streaming?: unknown;
  data?: unknown;
}

/** Object payload of the saved-message/run stream frames; fields copied
 * verbatim into ChatRecord keep their destination types. */
export interface StreamFrameData {
  id?: string | number;
  created_at?: string;
  turn_id?: string | null;
  run_id?: string;
  target_run_id?: unknown;
  status?: unknown;
  content?: unknown;
  refs?: unknown;
  [key: string]: unknown;
}

interface ActiveChatRun {
  run_id: string;
  session_id: string;
  turn_id?: string | null;
  status?: string;
  revision?: number;
  content?: ChatContent;
}

interface ActiveConnection {
  sessionId: string;
  messageId: string;
  runId?: string;
  transport: TransportMode;
  abort?: AbortController;
  ws?: WebSocket;
  botRecord?: ChatRecord;
  userRecord?: ChatRecord;
  completed?: boolean;
  errorShown?: boolean;
  botVisible?: boolean;
  deferredBeforeBot?: ChatRecord;
  followUpCaptured?: boolean;
  followUpTargetRunId?: string;
  /** Set by finalizeConnection; makes closing the exchange idempotent. */
  finished?: boolean;
}

interface SendMessageStreamOptions {
  sessionId: string;
  messageId: string;
  parts: MessagePart[];
  transport: TransportMode;
  enableStreaming?: boolean;
  enableReasoning?: boolean;
  selectedProvider?: string;
  selectedModel?: string;
  userRecord?: ChatRecord;
  botRecord: ChatRecord;
  skipUserHistory?: boolean;
  turnId?: string | null;
}

interface ContinueEditedMessageOptions {
  sessionId: string;
  sourceRecord: ChatRecord;
  enableStreaming?: boolean;
  enableReasoning?: boolean;
  selectedProvider?: string;
  selectedModel?: string;
}

interface CreateLocalExchangeOptions {
  sessionId: string;
  messageId: string;
  parts: MessagePart[];
}

interface SendButtonInteractionOptions {
  sessionId: string;
  sourceMessageId?: string | number;
  callbackData: string;
}

interface UseMessagesOptions {
  currentSessionId: Ref<string>;
  onSessionsChanged?: () => Promise<void> | void;
  onStreamUpdate?: (sessionId: string) => void;
  /** Called once when the server assigns the id for a just-started chat. */
  onSessionBound?: (sessionId: string) => void;
}

export function useMessages(options: UseMessagesOptions) {
  const { locale } = useI18n();
  const loadingMessagesState = ref(false);
  const sending = ref(false);
  const messagesBySession = reactive<Record<string, ChatRecord[]>>({});
  const loadedSessions = reactive<Record<string, boolean>>({});
  const sessionDetails = reactive<Record<string, Session>>({});
  const paginationBySession = reactive<Record<string, HistoryPaginationState>>(
    {},
  );
  const activeConnections = reactive<Record<string, ActiveConnection>>({});

  provide(viewActionKey, (viewId, input) => {
    const sessionId = options.currentSessionId.value;
    const messageId = input.interaction_id;
    const botRecord = reactive<ChatRecord>({
      id: `local-view-${messageId}`,
      created_at: new Date().toISOString(),
      content: { type: "bot", message: [], reasoning: "", isLoading: true },
    });
    const connection: ActiveConnection = {
      sessionId, messageId, transport: "sse", botRecord, botVisible: false,
    };
    let messageSaved = false;
    return streamViewAction(viewId, input, (payload) => {
      const frame = payload as StreamFrame;
      if (frame.type === "run_started") {
        connection.runId = (frame.data as StreamFrameData | null | undefined)?.run_id;
        return;
      }
      if (frame.type === "message_saved") messageSaved = true;
      processStreamPayload(botRecord, payload, undefined, connection);
      if (connection.botVisible) {
        activeConnections[messageId] = connection;
        options.onStreamUpdate?.(sessionId);
      }
    }, () => {
      delete activeConnections[messageId];
      if (messageSaved) void options.onSessionsChanged?.();
    });
  });

  const deferredBotAnchors = new WeakMap<ChatRecord, ChatRecord>();
  const attachmentBlobCache = new Map<string, Promise<string>>();
  const sessionLoadEpochs = reactive<Record<string, number>>({});
  const loadingSessionId = ref<string | null>(null);
  const sessionProjects = reactive<Record<string, ChatSessionProject | null>>(
    {},
  );

  const activeMessages = computed(() =>
    options.currentSessionId.value
      ? messagesBySession[options.currentSessionId.value] || []
      : [],
  );
  const loadingMessages = computed(
    () =>
      loadingMessagesState.value &&
      loadingSessionId.value === options.currentSessionId.value,
  );

  onBeforeUnmount(() => {
    cleanupConnections();
    for (const promise of attachmentBlobCache.values()) {
      promise.then((url) => URL.revokeObjectURL(url)).catch(() => {});
    }
    attachmentBlobCache.clear();
  });

  function isSessionRunning(sessionId: string) {
    return Object.values(activeConnections).some(
      (connection) => connection.sessionId === sessionId,
    );
  }

  function isUserMessage(msg: ChatRecord) {
    return messageContent(msg).type === "user";
  }

  function messageContent(msg: ChatRecord): ChatContent {
    return msg.content || { type: "bot", message: [] };
  }

  function messageParts(msg: ChatRecord): MessagePart[] {
    const parts = messageContent(msg).message;
    if (Array.isArray(parts)) return parts;
    if (typeof parts === "string") return [{ type: "plain", text: parts }];
    return [];
  }

  function isMessageStreaming(msg: ChatRecord, _msgIndex: number) {
    const sessionId = options.currentSessionId.value;
    if (!sessionId || isUserMessage(msg)) return false;
    return Object.values(activeConnections).some(
      (connection) =>
        connection.sessionId === sessionId &&
        connection.botVisible !== false &&
        (connection.botRecord === msg ||
          (connection.botRecord?.id != null &&
            String(connection.botRecord.id) === String(msg.id))),
    );
  }

  async function resolvePartMedia(part: MessagePart): Promise<void> {
    if (part.embedded_url) return;
    let cacheKey: string;
    let loader: () => Promise<Blob>;
    const storedFilename =
      typeof part.stored_filename === "string" ? part.stored_filename : "";
    const lookupFilename = storedFilename || part.filename || "";
    if (part.attachment_id) {
      cacheKey = `att:${part.attachment_id}`;
      loader = () => fileApi.loadContent(part.attachment_id || "");
    } else if (lookupFilename) {
      cacheKey = `file:${lookupFilename}`;
      loader = () => fileApi.loadByName(lookupFilename);
    } else {
      return;
    }
    let promise = attachmentBlobCache.get(cacheKey);
    if (!promise) {
      promise = loader().then((blob) => URL.createObjectURL(blob));
      attachmentBlobCache.set(cacheKey, promise);
    }
    try {
      part.embedded_url = await promise;
    } catch (e) {
      attachmentBlobCache.delete(cacheKey);
      console.error("Failed to resolve media:", cacheKey, e);
    }
  }

  async function resolveRecordMedia(records: ChatRecord[]) {
    const mediaTypes = ["image", "record", "video"];
    const tasks: Promise<void>[] = [];
    for (const record of records) {
      for (const part of record.content?.message || []) {
        if (
          mediaTypes.includes(part.type) &&
          !part.embedded_url &&
          (part.attachment_id || part.stored_filename || part.filename)
        ) {
          tasks.push(resolvePartMedia(part));
        }
      }
    }
    await Promise.all(tasks);
  }

  async function loadSessionMessages(
    sessionId: string,
    resumeRuns = true,
    showLoading = true,
    preserveLoadedPages = false,
  ) {
    if (!sessionId) return;
    if (showLoading) {
      loadingMessagesState.value = true;
      loadingSessionId.value = sessionId;
    }
    const epoch = (sessionLoadEpochs[sessionId] || 0) + 1;
    sessionLoadEpochs[sessionId] = epoch;
    try {
      const response = await chatApi.getSession(sessionId, {
        page: 1,
        page_size: 50,
      });
      if (response.data?.status !== "ok") {
        throw new Error(
          response.data?.message || "Failed to load session messages",
        );
      }
      const payload = (response.data?.data || {}) as SessionHistoryPayload;
      const history = payload.history || [];
      const records: ChatRecord[] = history.map(
        (record): ChatRecord => normalizeHistoryRecord(record),
      );
      attachThreads(records, payload.threads || []);
      await resolveRecordMedia(records);
      if (sessionLoadEpochs[sessionId] !== epoch) return;
      // A completion refresh must not replace a new turn started during the fetch.
      if (preserveLoadedPages && isSessionRunning(sessionId)) return;
      // shortcut: the adapter has no history command and returns an empty
      // transcript; keep locally known turns instead of blanking the view.
      if (!records.length && (messagesBySession[sessionId] || []).length) {
        paginationBySession[sessionId] = {
          page: 1,
          page_size: 50,
          total: 0,
          has_more: false,
          loading: false,
          error: undefined,
        };
        sessionProjects[sessionId] = normalizeSessionProject(payload.project);
        if (payload.session) sessionDetails[sessionId] = payload.session;
        loadedSessions[sessionId] = true;
        return;
      }
      const previousPagination = paginationBySession[sessionId];
      if (preserveLoadedPages && previousPagination?.page > 1) {
        const refreshedById = new Map(
          records
            .filter((record) => record.id != null)
            .map((record) => [String(record.id), record]),
        );
        const existing = messagesBySession[sessionId] || [];
        const merged = existing.map(
          (record) => refreshedById.get(String(record.id)) || record,
        );
        const existingIds = new Set(
          existing
            .filter((record) => record.id != null)
            .map((record) => String(record.id)),
        );
        messagesBySession[sessionId] = [
          ...merged,
          ...records.filter(
            (record) =>
              record.id == null || !existingIds.has(String(record.id)),
          ),
        ];
        paginationBySession[sessionId] = {
          ...previousPagination,
          total: Number(payload.total) || previousPagination.total,
          has_more: previousPagination.has_more,
          loading: false,
          error: undefined,
        };
      } else {
        messagesBySession[sessionId] = records;
        paginationBySession[sessionId] = {
          page: Number(payload.page) || 1,
          page_size: Number(payload.page_size) || 50,
          total: Number(payload.total) || records.length,
          has_more: Boolean(payload.has_more),
          loading: false,
        };
      }
      sessionProjects[sessionId] = normalizeSessionProject(payload.project);
      if (payload.session) sessionDetails[sessionId] = payload.session;
      loadedSessions[sessionId] = true;
      if (resumeRuns && Array.isArray(payload.active_runs)) {
        await restoreNextActiveRun(sessionId, payload.active_runs);
      }
    } catch (error) {
      if (sessionLoadEpochs[sessionId] !== epoch) return;
      console.error("Failed to load session messages:", error);
      messagesBySession[sessionId] = messagesBySession[sessionId] || [];
      const previousPagination = paginationBySession[sessionId];
      paginationBySession[sessionId] = {
        page: previousPagination?.page || 1,
        page_size: previousPagination?.page_size || 50,
        total: previousPagination?.total || messagesBySession[sessionId].length,
        has_more: previousPagination?.has_more || false,
        loading: false,
        error: String((error as Error)?.message || error),
      };
    } finally {
      if (
        showLoading &&
        sessionLoadEpochs[sessionId] === epoch &&
        loadingSessionId.value === sessionId
      ) {
        loadingMessagesState.value = false;
        loadingSessionId.value = null;
      }
    }
  }

  async function loadEarlierMessages(sessionId: string) {
    if (!sessionId) return;
    const state = paginationBySession[sessionId];
    if (!state || !state.has_more || state.loading) return;
    const epoch = sessionLoadEpochs[sessionId] || 0;
    const nextPage = state.page + 1;
    state.loading = true;
    state.error = undefined;
    try {
      const response = await chatApi.getSession(sessionId, {
        page: nextPage,
        page_size: state.page_size,
      });
      if (sessionLoadEpochs[sessionId] !== epoch) return;
      if (response.data?.status !== "ok") {
        throw new Error(
          response.data?.message || "Failed to load earlier messages",
        );
      }
      const payload = (response.data?.data || {}) as SessionHistoryPayload;
      const records = (payload.history || []).map(normalizeHistoryRecord);
      attachThreads(records, payload.threads || []);
      await resolveRecordMedia(records);
      if (sessionLoadEpochs[sessionId] !== epoch) return;
      const existing = messagesBySession[sessionId] || [];
      const existingIds = new Set(
        existing
          .filter((record) => record.id != null)
          .map((record) => String(record.id)),
      );
      const freshRecords = records.filter(
        (record: ChatRecord) =>
          record.id == null || !existingIds.has(String(record.id)),
      );
      messagesBySession[sessionId] = [...freshRecords, ...existing];
      state.page = Number(payload.page) || nextPage;
      state.total = Number(payload.total) || state.total;
      state.has_more = Boolean(payload.has_more);
    } catch (error) {
      if (sessionLoadEpochs[sessionId] !== epoch) return;
      state.error = String((error as Error)?.message || error);
      console.error("Failed to load earlier session messages:", error);
    } finally {
      if (sessionLoadEpochs[sessionId] === epoch) state.loading = false;
    }
  }

  async function restoreNextActiveRun(
    sessionId: string,
    activeRuns: ActiveChatRun[],
  ) {
    const run = activeRuns[0];
    if (!run?.run_id || isSessionRunning(sessionId)) return;

    const turnId = run.turn_id || null;
    const records = (messagesBySession[sessionId] || []).filter((record) => {
      return !(
        turnId &&
        record.turn_id === turnId &&
        messageContent(record).type === "bot"
      );
    });
    const botRecord = normalizeHistoryRecord({
      id: `active-run-${run.run_id}`,
      content: run.content || { type: "bot", message: [] },
      turn_id: turnId,
      created_at: new Date().toISOString(),
    });
    botRecord.content.isLoading = botRecord.content.message.length === 0;
    records.push(botRecord);
    messagesBySession[sessionId] = records;
    const restoredRecords = messagesBySession[sessionId];
    const reactiveBotRecord = restoredRecords[restoredRecords.length - 1];
    await resolveRecordMedia([reactiveBotRecord]);
    startResumeStream(sessionId, run.run_id, reactiveBotRecord);
  }

  function createLocalExchange({
    sessionId,
    messageId,
    parts,
  }: CreateLocalExchangeOptions) {
    loadedSessions[sessionId] = true;
    messagesBySession[sessionId] = messagesBySession[sessionId] || [];

    const userRecord = reactive<ChatRecord>({
      id: `local-user-${messageId}`,
      created_at: new Date().toISOString(),
      content: {
        type: "user",
        message: parts.map(stripUploadOnlyFields),
      },
    });

    const botRecord = reactive<ChatRecord>({
      id: `local-bot-${messageId}`,
      created_at: new Date().toISOString(),
      content: {
        type: "bot",
        message: [],
        reasoning: "",
        isLoading: true,
      },
    });

    const sessionMessages = messagesBySession[sessionId];
    if (isSessionRunning(sessionId)) {
      const activeBotConnections = Object.values(activeConnections).filter(
        (connection) =>
          connection.sessionId === sessionId &&
          connection.botVisible !== false &&
          connection.botRecord &&
          sessionMessages.includes(connection.botRecord),
      );
      const activeBotRecord =
        activeBotConnections[activeBotConnections.length - 1]?.botRecord;
      if (activeBotRecord) {
        const activeBotIndex = sessionMessages.indexOf(activeBotRecord);
        sessionMessages.splice(activeBotIndex, 0, userRecord);
        deferredBotAnchors.set(botRecord, activeBotRecord);
      } else {
        sessionMessages.push(userRecord);
      }
    } else {
      sessionMessages.push(userRecord, botRecord);
    }

    return {
      userRecord,
      botRecord,
    };
  }

  function sendMessageStream({
    sessionId,
    messageId,
    parts,
    transport,
    enableStreaming = true,
    enableReasoning = true,
    selectedProvider = "",
    selectedModel = "",
    botRecord,
    userRecord,
    skipUserHistory = false,
    turnId = null,
  }: SendMessageStreamOptions) {
    // shortcut: only the Tauri transport exists; the websocket mode is gone.
    void transport;
    startSseStream(
      sessionId,
      messageId,
      parts,
      botRecord,
      userRecord,
      enableStreaming,
      enableReasoning,
      selectedProvider,
      selectedModel,
      skipUserHistory,
      turnId,
    );
  }

  function sendButtonInteraction({
    sessionId,
    sourceMessageId,
    callbackData,
  }: SendButtonInteractionOptions) {
    if (!sessionId || !callbackData) return;
    const messageId = crypto.randomUUID?.() || `${Date.now()}-${Math.random()}`;
    const botRecord = reactive<ChatRecord>({
      id: `local-button-bot-${messageId}`,
      created_at: new Date().toISOString(),
      content: {
        type: "bot",
        message: [],
        reasoning: "",
        isLoading: true,
      },
    });

    startSseStream(
      sessionId,
      messageId,
      [
        {
          type: "button_interaction",
          callback_data: callbackData,
          source_message_id: sourceMessageId,
        },
      ],
      botRecord,
      undefined,
      true,
      true,
      "",
      "",
      true,
    );
  }

  async function editMessage(
    sessionId: string,
    record: ChatRecord,
    editedText: string,
  ) {
    if (!sessionId || record.id == null) return { needsRegenerate: false };
    const content = cloneContentWithEditedText(record, editedText);
    const response = await chatApi.updateMessage(sessionId, record.id, {
      content: content as unknown as Record<string, unknown>,
    });
    const payload = (response.data?.data || {}) as {
      message?: unknown;
      truncated_after_message?: unknown;
      needs_regenerate?: unknown;
    };
    const updated = payload.message
      ? normalizeHistoryRecord(payload.message)
      : null;
    if (updated) {
      Object.assign(record, updated);
      await resolveRecordMedia([record]);
    }
    if (payload.truncated_after_message) {
      truncateMessagesAfter(sessionId, record);
      const pagination = paginationBySession[sessionId];
      if (pagination?.has_more) {
        // Deleting later rows shifts OFFSET pages; restart from the newest page.
        pagination.page = 0;
        pagination.error = undefined;
      }
    }
    return {
      needsRegenerate: Boolean(payload.needs_regenerate),
      truncatedAfterMessage: Boolean(payload.truncated_after_message),
    };
  }

  function truncateMessagesAfter(sessionId: string, record: ChatRecord) {
    const records = messagesBySession[sessionId];
    if (!records?.length || record.id == null) return;
    const index = records.findIndex(
      (message) => String(message.id) === String(record.id),
    );
    if (index < 0) return;
    messagesBySession[sessionId] = records.slice(0, index + 1);
  }

  function continueEditedMessage({
    sessionId,
    sourceRecord,
    enableStreaming = true,
    enableReasoning = true,
    selectedProvider = "",
    selectedModel = "",
  }: ContinueEditedMessageOptions) {
    if (!sessionId) return;
    const parts = messageParts(sourceRecord).map(stripUploadOnlyFields);
    const messageId = crypto.randomUUID?.() || `${Date.now()}-${Math.random()}`;
    messagesBySession[sessionId] = messagesBySession[sessionId] || [];

    const botRecord: ChatRecord = {
      id: `local-edited-bot-${messageId}`,
      created_at: new Date().toISOString(),
      content: {
        type: "bot",
        message: [],
        reasoning: "",
        isLoading: true,
      },
    };
    messagesBySession[sessionId].push(botRecord);

    startSseStream(
      sessionId,
      messageId,
      parts,
      botRecord,
      undefined,
      enableStreaming,
      enableReasoning,
      selectedProvider,
      selectedModel,
      true,
      sourceRecord.turn_id || null,
    );
  }

  async function regenerateMessage(
    sessionId: string,
    botRecord: ChatRecord,
    selectedProvider = "",
    selectedModel = "",
    enableStreaming = true,
    enableReasoning = true,
  ) {
    if (!sessionId || botRecord.id == null) return;
    const targetMessageId = botRecord.id;
    const records = messagesBySession[sessionId] || [];
    const targetIndex = records.indexOf(botRecord);
    const userRecord = records.slice(0, targetIndex).reverse().find(
      (record) => record.content.type === "user" && record.turn_id === botRecord.turn_id,
    );
    if (targetIndex >= 0) messagesBySession[sessionId] = records.slice(0, targetIndex + 1);

    botRecord.id = `local-regenerate-${Date.now()}`;
    botRecord.created_at = new Date().toISOString();
    botRecord.content = {
      type: "bot",
      message: [],
      reasoning: "",
      isLoading: true,
    };

    const connection: ActiveConnection = {
      sessionId,
      messageId: String(botRecord.id),
      transport: "sse",
      botRecord,
      userRecord,
      botVisible: true,
    };
    activeConnections[connection.messageId] = connection;

    try {
      await streamChatEvents(
        {
          sessionId,
          message: "",
          provider: selectedProvider || null,
          model: selectedModel || null,
          enableStreaming,
          enableReasoning,
          locale: locale.value,
          mode: "regenerate",
          targetMessageId,
        },
        connection,
        botRecord,
        undefined,
      );
    } finally {
      // A stream that never reached `end` may have drifted from the server;
      // reload so the transcript matches the stored history again.
      if (!connection.completed && !isSessionRunning(sessionId)) {
        await loadSessionMessages(sessionId, true, false, true);
      }
      await options.onSessionsChanged?.();
    }
  }

  async function stopSession(sessionId: string) {
    if (!sessionId) return;
    await chatApi.stopSession(sessionId);
  }

  function cleanupConnections() {
    Object.values(activeConnections).forEach((connection) => {
      connection.finished = true;
      connection.abort?.abort();
    });
    Object.keys(activeConnections).forEach((messageId) => {
      delete activeConnections[messageId];
    });
  }

  function normalizeHistoryRecord(record: unknown): ChatRecord {
    const source = record as HistoryRecord;
    const content = (source.content || {}) as HistoryRecordContent;
    const normalizedMessage = normalizeMessageParts(
      content.message || [],
      content.reasoning || "",
    );
    const normalizedContent: ChatContent = {
      type: content.type || (source.sender_id === "bot" ? "bot" : "user"),
      message: normalizedMessage,
      reasoning: extractReasoningText(
        normalizedMessage,
        content.reasoning || "",
      ),
      agentStats: content.agentStats || content.agent_stats,
      refs: content.refs,
    };

    return {
      ...source,
      content: normalizedContent,
    };
  }

  function attachThreads(records: ChatRecord[], threads: ChatThread[]) {
    const threadsByMessage = new Map<string, ChatThread[]>();
    for (const thread of threads) {
      const key = String(thread.parent_message_id);
      const list = threadsByMessage.get(key) || [];
      list.push(thread);
      threadsByMessage.set(key, list);
    }
    for (const record of records) {
      const key = record.id == null ? "" : String(record.id);
      record.threads = threadsByMessage.get(key) || [];
    }
  }

  // Island glue: one upstream payload per our ChatStreamEvent, routed into
  // the unchanged accumulator (processStreamPayload).
  function streamEventToPayload(event: ChatStreamEvent) {
    if (event.type === "delta") {
      if (event.chain === "reasoning") {
        return { type: "plain", chain_type: "reasoning", data: event.text };
      }
      if (event.chain === "tool_call") {
        return { type: "plain", chain_type: "tool_call", data: event.text };
      }
      if (event.chain === "tool_call_result") {
        return {
          type: "plain",
          chain_type: "tool_call_result",
          data: event.text,
        };
      }
      return { type: "plain", data: event.text, streaming: true };
    }
    if (event.type === "agent_stats") {
      return { type: "agent_stats", data: event.data };
    }
    if (event.type === "run_snapshot") {
      return { type: "run_snapshot", data: event.data };
    }
    if (event.type === "complete") {
      return { type: "complete", data: event.data };
    }
    if (event.type === "done") return { type: "end" };
    if (event.type === "error") return { type: "error", data: event.message };
    return null;
  }

  // The first stream event carries the server-assigned session id for a chat
  // started without one; move the local records under the real id.
  function bindStreamSession(connection: ActiveConnection, sessionId: string) {
    const localId = connection.sessionId;
    connection.sessionId = sessionId;
    if (localId) return;
    if (messagesBySession[""]) {
      messagesBySession[sessionId] = messagesBySession[""];
      delete messagesBySession[""];
    }
    if (loadedSessions[""]) {
      loadedSessions[sessionId] = true;
      delete loadedSessions[""];
    }
    const pendingPagination = paginationBySession[""];
    if (pendingPagination) {
      paginationBySession[sessionId] = pendingPagination;
      delete paginationBySession[""];
    }
    options.onSessionBound?.(sessionId);
  }

  // One Tauri stream exchange: events accumulate into the bot record the same
  // way for send and regenerate, and every exit path closes the connection.
  function streamChatEvents(
    input: Omit<ChatSendInput, "instanceId">,
    connection: ActiveConnection,
    botRecord: ChatRecord,
    userRecord?: ChatRecord,
  ) {
    return sendChatMessage(
      { instanceId: getChatInstance(), ...input },
      (event) => {
        if (event.type === "session") {
          bindStreamSession(connection, event.session_id);
          return;
        }
        const payload = streamEventToPayload(event);
        if (!payload) return;
        processStreamPayload(botRecord, payload, userRecord, connection);
        options.onStreamUpdate?.(connection.sessionId);
        // Terminal events close the exchange immediately; the promise settle
        // below covers streams that end without one.
        if (event.type === "done" || event.type === "error") {
          finalizeConnection(connection);
        }
      },
    )
      .catch((error) => {
        console.error("Chat stream failed:", error);
        finalizeConnection(connection, error);
      })
      .finally(() => {
        // The transport can settle without a terminal event; always close.
        finalizeConnection(connection);
      });
  }

  function startResumeStream(
    sessionId: string,
    runId: string,
    botRecord: ChatRecord,
  ) {
    const connection: ActiveConnection = {
      sessionId,
      messageId: runId,
      runId,
      transport: "sse",
      botRecord,
      botVisible: true,
    };
    activeConnections[runId] = connection;

    void resumeChatRun(getChatInstance(), runId, (event) => {
      if (connection.finished || activeConnections[runId] !== connection) return;
      const payload = streamEventToPayload(event);
      if (!payload) return;
      processStreamPayload(botRecord, payload, undefined, connection);
      options.onStreamUpdate?.(sessionId);
      if (event.type === "error") {
        finalizeConnection(connection);
      }
    })
      .catch((error) => {
        if (activeConnections[runId] !== connection) return;
        console.error("Resume chat stream failed:", error);
        finalizeConnection(connection, error);
      })
      .finally(async () => {
        if (activeConnections[runId] !== connection) return;
        const completed = connection.completed === true;
        finalizeConnection(connection);
        if (completed) {
          await loadSessionMessages(sessionId, true, false, true);
        }
      });
  }

  function startSseStream(
    sessionId: string,
    messageId: string,
    parts: MessagePart[],
    botRecord: ChatRecord,
    userRecord: ChatRecord | undefined,
    enableStreaming: boolean,
    enableReasoning: boolean,
    selectedProvider: string,
    selectedModel: string,
    skipUserHistory = false,
    turnId: string | null = null,
  ) {
    const connection: ActiveConnection = {
      sessionId,
      messageId,
      transport: "sse",
      botRecord,
      userRecord,
      botVisible: messagesBySession[sessionId]?.includes(botRecord) ?? false,
      deferredBeforeBot: deferredBotAnchors.get(botRecord),
    };
    activeConnections[messageId] = connection;

    streamChatEvents(
      {
        sessionId: sessionId || null,
        message: parts.map(partToPayload),
        provider: selectedProvider || null,
        model: selectedModel || null,
        enableStreaming,
        enableReasoning,
        skipUserHistory,
        turnId,
        locale: locale.value,
      },
      connection,
      botRecord,
      userRecord,
    );
  }

  // Finalization must not depend on a terminal event: the stream can end
  // without one. Every exit path calls this, and only the first call applies.
  function finalizeConnection(connection: ActiveConnection, error?: unknown) {
    if (connection.finished) return;
    connection.finished = true;
    ensureBotRecordVisible(connection);
    if (connection.botRecord) {
      if (error !== undefined) {
        appendError(connection.botRecord, error, "connection_error");
      }
      markMessageStarted(connection.botRecord);
    }
    delete activeConnections[connection.messageId];
    void options.onSessionsChanged?.();
  }

  function ensureBotRecordVisible(connection: ActiveConnection) {
    const { botRecord, userRecord } = connection;
    if (!botRecord) return;
    const records =
      messagesBySession[connection.sessionId] ||
      (messagesBySession[connection.sessionId] = []);
    if (records.includes(botRecord)) {
      connection.botVisible = true;
      return;
    }
    if (!userRecord) {
      records.push(botRecord);
      connection.botVisible = true;
      return;
    }

    const userIndex = records.indexOf(userRecord);
    let insertionAnchor = connection.deferredBeforeBot;
    if (insertionAnchor) {
      for (const candidate of Object.values(activeConnections)) {
        if (candidate.messageId === connection.messageId) break;
        if (
          candidate.sessionId === connection.sessionId &&
          candidate.deferredBeforeBot === connection.deferredBeforeBot &&
          candidate.botVisible &&
          candidate.botRecord &&
          records.includes(candidate.botRecord)
        ) {
          insertionAnchor = candidate.botRecord;
        }
      }
    }
    const anchorIndex = insertionAnchor ? records.indexOf(insertionAnchor) : -1;
    if (anchorIndex >= 0) {
      records.splice(anchorIndex + 1, 0, botRecord);
    } else if (userIndex >= 0) {
      records.splice(userIndex + 1, 0, botRecord);
    } else {
      records.push(botRecord);
    }
    connection.botVisible = true;
  }

  function processStreamPayload(
    botRecord: ChatRecord,
    payload: unknown,
    userRecord?: ChatRecord,
    connection?: ActiveConnection,
  ) {
    const frame = payload as StreamFrame | null | undefined;
    const normalized =
      frame?.ct === "chat"
        ? { ...frame, type: frame.type || frame.t }
        : frame;
    const msgType = (normalized?.type || normalized?.t) as string;
    const chainType = normalized?.chain_type;
    const data = normalized?.data ?? "";
    const dataRecord = data as StreamFrameData;

    if (msgType === "follow_up_captured") {
      if (connection) {
        connection.followUpCaptured = true;
        connection.followUpTargetRunId = String(dataRecord?.target_run_id || "");
        const target = Object.values(activeConnections).find(
          (candidate) =>
            candidate.runId === connection.followUpTargetRunId &&
            candidate.botRecord,
        );
        const records = messagesBySession[connection.sessionId] || [];
        if (target?.botRecord && connection.userRecord) {
          const userIndex = records.indexOf(connection.userRecord);
          const targetIndex = records.indexOf(target.botRecord);
          if (targetIndex >= 0) {
            if (userIndex > targetIndex) {
              records.splice(userIndex, 1);
              const updatedTargetIndex = records.indexOf(target.botRecord);
              records.splice(updatedTargetIndex, 0, connection.userRecord);
            } else if (userIndex < 0) {
              records.splice(targetIndex, 0, connection.userRecord);
            }
            connection.deferredBeforeBot = target.botRecord;
          } else if (userIndex < 0) {
            records.push(connection.userRecord);
          }
        }
      }
      return;
    }
    if (msgType === "run_started") {
      if (connection) {
        connection.runId = String(dataRecord?.run_id || connection.messageId);
        ensureBotRecordVisible(connection);
      }
      return;
    }
    if (msgType === "session_id" || msgType === "session_bound") return;
    if (connection && msgType !== "user_message_saved" && msgType !== "end") {
      ensureBotRecordVisible(connection);
    }
    if (msgType === "run_snapshot") {
      const snapshot = data && typeof data === "object" ? (data as StreamFrameData) : {};
      const snapshotRecord = normalizeHistoryRecord({
        id: `active-run-${snapshot.run_id || "unknown"}`,
        content: snapshot.content || { type: "bot", message: [] },
        turn_id: snapshot.turn_id || null,
      });
      snapshotRecord.content.isLoading =
        snapshot.status === "running" &&
        snapshotRecord.content.message.length === 0;
      botRecord.content = snapshotRecord.content;
      botRecord.turn_id = snapshotRecord.turn_id;
      void resolveRecordMedia([botRecord]);
      return;
    }
    if (msgType === "user_message_saved") {
      if (userRecord) {
        userRecord.id = dataRecord?.id || userRecord.id;
        userRecord.created_at = dataRecord?.created_at || userRecord.created_at;
        userRecord.turn_id =
          dataRecord?.turn_id || userRecord.turn_id;
      }
      return;
    }
    if (msgType === "message_saved") {
      markMessageStarted(botRecord);
      botRecord.id = dataRecord?.id || botRecord.id;
      botRecord.created_at = dataRecord?.created_at || botRecord.created_at;
      botRecord.turn_id =
        dataRecord?.turn_id || botRecord.turn_id;
      if (dataRecord?.refs) {
        messageContent(botRecord).refs = dataRecord.refs;
      }
      return;
    }
    if (msgType === "agent_stats" || chainType === "agent_stats") {
      markMessageStarted(botRecord);
      messageContent(botRecord).agentStats = dataRecord;
      return;
    }
    if (msgType === "error") {
      markMessageStarted(botRecord);
      appendError(botRecord, data);
      return;
    }
    if (msgType === "complete" || msgType === "break") {
      markMessageStarted(botRecord);
      const finalText = payloadText(data);
      const existingText = botRecord.content.message
        .filter((part) => part.type === "plain")
        .map((part) => part.text || "")
        .join("");
      const missingText = finalText.slice(existingText.length);
      if (
        msgType === "complete" &&
        missingText &&
        finalText.startsWith(existingText)
      ) {
        appendPlain(botRecord, missingText);
      } else if (finalText && !hasPlainText(botRecord)) {
        appendPlain(botRecord, finalText, false);
      }
      return;
    }
    if (msgType === "end") {
      if (connection) connection.completed = true;
      markMessageStarted(botRecord);
      return;
    }

    if (msgType === "plain") {
      markMessageStarted(botRecord);
      if (chainType === "reasoning") {
        appendReasoningPart(botRecord, payloadText(data));
        return;
      }
      if (chainType === "tool_call") {
        upsertToolCall(botRecord, parseJsonSafe(data));
        return;
      }
      if (chainType === "tool_call_result") {
        finishToolCall(botRecord, parseJsonSafe(data));
        return;
      }
      appendPlain(botRecord, payloadText(data), (normalized as StreamFrame).streaming !== false);
      return;
    }

    if ((msgType === "actionrow" || msgType === "view") && data && typeof data === "object") {
      markMessageStarted(botRecord);
      messageContent(botRecord).message.push({
        ...(data as Record<string, unknown>),
        type: msgType,
        ...(msgType === "view" ? { workbenchLive: true } : {}),
      });
      return;
    }

    if (["image", "record", "file", "video"].includes(msgType)) {
      markMessageStarted(botRecord);
      const rawFilename = String(data)
        .replace("[IMAGE]", "")
        .replace("[RECORD]", "")
        .replace("[FILE]", "")
        .replace("[VIDEO]", "");
      const separatorIndex = rawFilename.indexOf("|");
      const storedFilename =
        separatorIndex >= 0
          ? rawFilename.slice(0, separatorIndex)
          : rawFilename;
      const displayFilename =
        separatorIndex >= 0
          ? rawFilename.slice(separatorIndex + 1)
          : storedFilename;
      const filename = displayFilename || storedFilename;
      const mediaPart: MessagePart = { type: msgType, filename };
      if (storedFilename && storedFilename !== filename) {
        mediaPart.stored_filename = storedFilename;
      }
      if (msgType !== "file") {
        resolvePartMedia(mediaPart).then(() => {
          messageContent(botRecord).message.push(mediaPart);
        });
      } else {
        messageContent(botRecord).message.push(mediaPart);
      }
    }
  }

  return {
    loadingMessages,
    sending,
    messagesBySession,
    loadedSessions,
    sessionDetails,
    paginationBySession,
    sessionProjects,
    activeMessages,
    isSessionRunning,
    isUserMessage,
    isMessageStreaming,
    messageContent,
    messageParts,
    loadSessionMessages,
    loadEarlierMessages,
    createLocalExchange,
    sendMessageStream,
    sendButtonInteraction,
    editMessage,
    continueEditedMessage,
    regenerateMessage,
    stopSession,
    cleanupConnections,
  };
}

function cloneContentWithEditedText(
  record: ChatRecord,
  editedText: string,
): ChatContent {
  const content = record.content || { type: "bot", message: [] };
  const message = Array.isArray(content.message)
    ? content.message.map((part) => ({ ...part }))
    : [];
  let replaced = false;
  for (const part of message) {
    if (part.type === "plain") {
      part.text = editedText;
      replaced = true;
      break;
    }
  }
  if (!replaced && editedText) {
    message.push({ type: "plain", text: editedText });
  }
  return {
    ...content,
    message,
  };
}

function partToPayload(part: MessagePart): ChatOutgoingPart {
  if (part.type === "plain") {
    return { type: "plain", text: part.text || "" };
  }
  if (part.type === "reply") {
    return {
      type: "reply",
      message_id: part.message_id,
      selected_text: part.selected_text || "",
    };
  }
  if (part.type === "button_interaction") {
    const sourceMessageId = part.source_message_id;
    return createButtonInteractionMessage(
      typeof part.callback_data === "string" ? part.callback_data : "",
      typeof sourceMessageId === "string" || typeof sourceMessageId === "number"
        ? sourceMessageId
        : undefined,
    )[0];
  }
  return {
    type: part.type,
    attachment_id:
      typeof part.attachment_id === "string" ? part.attachment_id : undefined,
    filename: typeof part.filename === "string" ? part.filename : undefined,
  };
}

function stripUploadOnlyFields(part: MessagePart): MessagePart {
  const copied = { ...part };
  delete copied.path;
  return copied;
}

function normalizeSessionProject(value: unknown): ChatSessionProject | null {
  if (!value || typeof value !== "object") return null;
  const project = value as Record<string, unknown>;
  if (
    typeof project.project_id !== "string" ||
    typeof project.title !== "string"
  ) {
    return null;
  }

  return {
    project_id: project.project_id,
    title: project.title,
    emoji: typeof project.emoji === "string" ? project.emoji : undefined,
  };
}

export function normalizeMessageParts(
  parts: unknown,
  fallbackReasoning = "",
): MessagePart[] {
  const normalizedParts = normalizePartsInternal(parts);
  if (
    fallbackReasoning &&
    !normalizedParts.some((part) => part.type === "think")
  ) {
    normalizedParts.unshift({ type: "think", think: fallbackReasoning });
  }
  return normalizedParts;
}

export function extractReasoningText(
  parts: MessagePart[] | unknown,
  fallbackReasoning = "",
) {
  const normalizedParts = Array.isArray(parts)
    ? parts
    : normalizeMessageParts(parts, fallbackReasoning);
  const text = normalizedParts
    .filter((part) => part.type === "think")
    .map((part) => String(part.think || ""))
    .join("");
  return text || fallbackReasoning;
}

export function reasoningActivityCounts(
  parts: MessagePart[] | unknown,
  fallbackReasoning = "",
) {
  const normalizedParts = Array.isArray(parts)
    ? parts
    : normalizeMessageParts(parts, fallbackReasoning);
  let thinkCount = 0;
  let toolCount = 0;

  for (const part of normalizedParts) {
    if (part.type === "think" && String(part.think || "").trim()) {
      thinkCount += 1;
    }
    if (part.type === "tool_call" && Array.isArray(part.tool_calls)) {
      toolCount += part.tool_calls.length;
    }
  }

  return { thinkCount, toolCount };
}

export function reasoningActivityTitle(
  counts: ReturnType<typeof reasoningActivityCounts>,
  tm: (key: string, params?: Record<string, string | number>) => string,
) {
  return (
    [
      counts.thinkCount > 0
        ? tm("reasoning.thinkSummary", { count: counts.thinkCount })
        : "",
      counts.toolCount > 0
        ? tm("reasoning.toolSummary", { count: counts.toolCount })
        : "",
    ]
      .filter(Boolean)
      .join(tm("reasoning.summarySeparator")) || tm("reasoning.thinking")
  );
}

export function displayParts(content: ChatContent): MessagePart[] {
  return messageBlocks(content)
    .filter((block) => block.kind === "content")
    .flatMap((block) => block.parts);
}

export function messageBlocks(content: ChatContent): MessageDisplayBlock[] {
  const parts = Array.isArray(content.message)
    ? content.message
    : normalizeMessageParts(content.message, content.reasoning || "");

  const blocks: MessageDisplayBlock[] = [];
  let currentKind: MessageDisplayBlock["kind"] | null = null;
  let currentParts: MessagePart[] = [];

  for (const part of parts) {
    if (isEmptyPlainPart(part)) continue;

    const nextKind: MessageDisplayBlock["kind"] = isThinkingPart(part)
      ? "thinking"
      : "content";

    if (currentKind !== nextKind) {
      if (currentKind && currentParts.length) {
        blocks.push({ kind: currentKind, parts: currentParts });
      }
      currentKind = nextKind;
      currentParts = [{ ...part }];
      continue;
    }

    currentParts.push({ ...part });
  }

  if (currentKind && currentParts.length) {
    blocks.push({ kind: currentKind, parts: currentParts });
  }

  if (!blocks.length && content.reasoning) {
    return [
      {
        kind: "thinking",
        parts: [{ type: "think", think: String(content.reasoning) }],
      },
    ];
  }

  return blocks;
}

function normalizePartsInternal(parts: unknown): MessagePart[] {
  if (typeof parts === "string") {
    return parts ? [{ type: "plain", text: parts }] : [];
  }
  if (!Array.isArray(parts)) return [];
  return (parts as unknown[]).map((part) => {
    if (!part || typeof part !== "object") {
      return { type: "plain", text: String(part ?? "") };
    }
    const item = part as Record<string, unknown>;
    if (item.type === "reasoning") {
      return {
        ...item,
        type: "think",
        think: String(item.think ?? item.text ?? ""),
      };
    }
    return { ...item } as MessagePart;
  });
}

function isEmptyPlainPart(part: MessagePart) {
  return part.type === "plain" && !String(part.text || "");
}

function isThinkingPart(part: MessagePart) {
  return part.type === "think" || part.type === "tool_call";
}

/** Preserve error identity across stream transports and thread messages. */
export function appendError(record: ChatRecord, error: unknown, code = "agent_error") {
  markMessageStarted(record);
  const data = error && typeof error === "object"
    ? error as { code?: unknown; message?: unknown }
    : undefined;
  record.content.message.push({
    type: "error",
    code: typeof data?.code === "string" ? data.code : code,
    message: typeof data?.message === "string" ? data.message : payloadText(error),
  });
}

export function appendPlain(record: ChatRecord, text: string, append = true) {
  markMessageStarted(record);
  const content = record.content;
  let last = content.message[content.message.length - 1];
  if (!last || last.type !== "plain") {
    last = { type: "plain", text: "" };
    content.message.push(last);
  }
  last.text = append ? `${last.text || ""}${text}` : text;
}

export function appendReasoningPart(record: ChatRecord, text: string) {
  markMessageStarted(record);
  if (!text) return;
  const content = record.content;
  const last = content.message[content.message.length - 1];
  if (last?.type === "think") {
    last.think = `${String(last.think || "")}${text}`;
  } else {
    content.message.push({ type: "think", think: text });
  }
  content.reasoning = extractReasoningText(content.message);
}

export function upsertToolCall(record: ChatRecord, toolCall: unknown) {
  markMessageStarted(record);
  if (!toolCall || typeof toolCall !== "object") return;
  const call = toolCall as ToolCall;
  const targetId = call.id;
  if (targetId != null) {
    for (const part of record.content.message) {
      if (part.type !== "tool_call" || !Array.isArray(part.tool_calls))
        continue;
      const matched = part.tool_calls.find((item) => item.id === targetId);
      if (matched) {
        Object.assign(matched, call);
        return;
      }
    }
  }
  record.content.message.push({
    type: "tool_call",
    tool_calls: [{ ...call }],
  });
}

export function finishToolCall(record: ChatRecord, result: unknown) {
  markMessageStarted(record);
  if (!result || typeof result !== "object") return;
  const outcome = result as ToolCall;
  const targetId = outcome.id;
  for (const part of record.content.message) {
    if (part.type !== "tool_call" || !Array.isArray(part.tool_calls)) continue;
    const tool = part.tool_calls.find((item) => item.id === targetId);
    if (tool) {
      tool.result = outcome.result;
      tool.finished_ts = outcome.ts || Date.now() / 1000;
      return;
    }
  }
  record.content.message.push({
    type: "tool_call",
    tool_calls: [
      {
        id: targetId,
        result: outcome.result,
        finished_ts: outcome.ts || Date.now() / 1000,
      },
    ],
  });
}

export function markMessageStarted(record: ChatRecord) {
  record.content.isLoading = false;
}

export function hasPlainText(record: ChatRecord) {
  return record.content.message.some(
    (part) =>
      part.type === "plain" && typeof part.text === "string" && part.text,
  );
}

export function payloadText(value: unknown) {
  if (typeof value === "string") return value;
  if (value == null) return "";
  if (typeof value === "object") {
    const payload = value as Record<string, unknown>;
    if (typeof payload.text === "string") return payload.text;
    if (typeof payload.content === "string") return payload.content;
    if (typeof payload.message === "string") return payload.message;
  }
  return String(value);
}

export function parseJsonSafe(value: unknown) {
  if (typeof value !== "string") return value;
  try {
    return JSON.parse(value);
  } catch {
    return value;
  }
}

if (import.meta.vitest) {
  const { describe, expect, it } = import.meta.vitest;

  describe("partToPayload", () => {
    it("keeps upstream fields and drops browser-only state", () => {
      expect(
        partToPayload({
          type: "reply",
          message_id: 42,
          selected_text: "context",
          embedded_url: "blob:local",
        }),
      ).toEqual({ type: "reply", message_id: 42, selected_text: "context" });
      expect(
        partToPayload({
          type: "image",
          attachment_id: "att-1",
          filename: "image.png",
          embedded_url: "blob:local",
        }),
      ).toEqual({
        type: "image",
        attachment_id: "att-1",
        filename: "image.png",
      });
    });
  });
}
