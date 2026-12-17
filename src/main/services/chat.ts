/**
 * Chat window service: typed wrappers for the pinned backend contract and the
 * window plumbing (`open_chat_window`, `chat_window_target`).
 *
 * Stream events from the backend are validated and normalized here; dashboard
 * API traffic is forwarded raw through `dashboard_api_request`.
 */

import { Events } from "@wailsio/runtime";
import {
  ChatFetchMedia,
  ChatResumeRun,
  ChatSendMessage,
  ChatUploadFile,
  DashboardApiRequest,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/chatservice.js";
import {
  ChatWindowTarget,
  OpenChatWindow,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/windowservice.js";

type UnlistenFn = () => void;

export type ChatStreamEvent =
  | { type: "session"; session_id: string }
  | {
      type: "delta";
      text: string;
      /** Set for reasoning / tool-call output; absent for normal reply text. */
      chain?: string | null;
    }
  | { type: "agent_stats"; data: unknown }
  | { type: "run_snapshot"; data: unknown }
  | { type: "complete"; data: unknown }
  | { type: "done" }
  | { type: "error"; message: string };

/** One rendered bubble in the chat transcript. */
export interface ChatMessage {
  id: number;
  role: "user" | "bot";
  content: string;
  /** True while stream deltas may still arrive for this bubble. */
  streaming: boolean;
  /** True when the reply ended in a stream error; content holds the reason. */
  failed: boolean;
}

export interface ChatButtonInteractionPart {
  type: "button_interaction";
  callback_data: string;
  source_message_id?: string | number;
}

export interface ChatOutgoingPart {
  type: string;
  text?: string;
  message_id?: string | number;
  selected_text?: string;
  callback_data?: string;
  source_message_id?: string | number;
  attachment_id?: string;
  filename?: string;
}

export type ChatOutgoingMessage = string | ChatOutgoingPart[];

export function createButtonInteractionMessage(
  callbackData: string,
  sourceMessageId?: string | number,
): [ChatButtonInteractionPart] {
  const part: ChatButtonInteractionPart = {
    type: "button_interaction",
    callback_data: callbackData,
  };
  if (sourceMessageId !== undefined) {
    part.source_message_id = sourceMessageId;
  }
  return [part];
}

export interface ChatSendInput {
  instanceId: string;
  /** Null starts a new session; the backend creates it and emits `session`. */
  sessionId: string | null;
  message: ChatOutgoingMessage;
  /** Owner provider of the selected model; AstrBot resolves both together. */
  provider: string | null;
  model: string | null;
  enableStreaming?: boolean;
  enableReasoning?: boolean;
  skipUserHistory?: boolean;
  turnId?: string | null;
  locale?: string | null;
  /**
   * `send` (default) posts a new message; `regenerate` re-runs the turn of
   * `targetMessageId` inside `sessionId` without creating a new session.
   */
  mode?: "send" | "regenerate";
  /** History message the regenerate mode re-runs; ignored by `send`. */
  targetMessageId?: string | number | null;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function readString(value: unknown): string {
  return typeof value === "string" ? value : "";
}

function toChatStreamEvent(value: unknown): ChatStreamEvent | null {
  if (!isRecord(value)) {
    return null;
  }
  switch (value.type) {
    case "session":
      return typeof value.session_id === "string" && value.session_id !== ""
        ? { type: "session", session_id: value.session_id }
        : null;
    case "delta":
      return {
        type: "delta",
        text: readString(value.text),
        chain: typeof value.chain === "string" && value.chain !== ""
          ? value.chain
          : null,
      };
    case "agent_stats":
      return { type: "agent_stats", data: value.data };
    case "run_snapshot":
      return { type: "run_snapshot", data: value.data };
    case "complete":
      return { type: "complete", data: value.data };
    case "done":
      return { type: "done" };
    case "error":
      return {
        type: "error",
        message: readString(value.message),
      };
    default:
      return null;
  }
}

/**
 * Forwards one authenticated dashboard API request through Rust. `path` is
 * rooted at the instance dashboard, e.g. `/api/v1/chat/sessions`; the backend
 * enforces the allowlist. Resolves with the raw JSON envelope
 * `{ status, message, data }`.
 */
export function dashboardApiRequest(
  instanceId: string,
  method: string,
  path: string,
  body?: unknown,
): Promise<unknown> {
  return DashboardApiRequest(instanceId, method, path, body ?? null);
}

export interface ChatUploadInput {
  filename: string;
  contentType: string;
  base64: string;
}

export interface ChatUploadedFile {
  attachment_id: string;
  filename: string;
  type: "image" | "file" | "record" | "video";
}

export async function uploadChatFile(
  instanceId: string,
  input: ChatUploadInput,
): Promise<ChatUploadedFile> {
  const value: unknown = await ChatUploadFile(
    instanceId,
    input.filename,
    input.contentType,
    input.base64,
  );
  if (
    !isRecord(value) ||
    typeof value.attachment_id !== "string" ||
    value.attachment_id === "" ||
    typeof value.filename !== "string" ||
    value.filename === "" ||
    !["image", "file", "record", "video"].includes(String(value.type))
  ) {
    throw new Error("Invalid upload response");
  }
  return {
    attachment_id: value.attachment_id,
    filename: value.filename,
    type: value.type as ChatUploadedFile["type"],
  };
}

/** One media file fetched through the authenticated dashboard proxy. */
export interface ChatMediaPayload {
  mime: string;
  base64: string;
}

/**
 * Fetches one chat attachment as base64. The dashboard origin and JWT stay in
 * Rust; the island turns the payload into a blob URL.
 */
export async function fetchChatMedia(
  instanceId: string,
  path: string,
): Promise<ChatMediaPayload> {
  const payload = await ChatFetchMedia(instanceId, path);
  return { mime: payload.mime, base64: payload.base64 };
}

function newRequestID(): string {
  if (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function") {
    return crypto.randomUUID();
  }
  return `${Date.now()}-${Math.random().toString(36).slice(2)}`;
}

function subscribeChatStream(
  requestID: string,
  onEvent: (event: ChatStreamEvent) => void,
): () => void {
  const cancel = Events.On(`chat-stream:${requestID}` as never, (event) => {
    const parsed = toChatStreamEvent(event.data);
    if (parsed) {
      onEvent(parsed);
    }
  });
  return () => {
    try {
      (cancel as () => void)();
    } catch {
      // The listener is already gone.
    }
  };
}

/**
 * Sends one message and resolves when the stream completes. Streamed events
 * are delivered on a per-request Wails event; malformed events are dropped.
 */
export async function sendChatMessage(
  input: ChatSendInput,
  onEvent: (event: ChatStreamEvent) => void,
): Promise<void> {
  const requestID = newRequestID();
  const unsubscribe = subscribeChatStream(requestID, onEvent);
  try {
    await ChatSendMessage(
      input.instanceId,
      input.sessionId,
      input.message,
      input.provider,
      input.model,
      input.enableStreaming ?? true,
      input.enableReasoning ?? true,
      input.skipUserHistory ?? false,
      input.turnId ?? null,
      input.locale ?? null,
      input.mode ?? null,
      input.targetMessageId == null ? null : String(input.targetMessageId),
      requestID,
    );
  } finally {
    unsubscribe();
  }
}

/** Reconnects to an active run and resolves when its stream completes. */
export async function resumeChatRun(
  instanceId: string,
  runId: string,
  onEvent: (event: ChatStreamEvent) => void,
): Promise<void> {
  const requestID = newRequestID();
  const unsubscribe = subscribeChatStream(requestID, onEvent);
  try {
    await ChatResumeRun(instanceId, runId, requestID);
  } finally {
    unsubscribe();
  }
}

/**
 * Opens (or focuses) the chat window. An `instanceId` switches the window to
 * that instance; omitting it keeps the current conversation.
 */
export function openChatWindow(instanceId: string | null = null): Promise<void> {
  return OpenChatWindow(instanceId);
}

export function getChatWindowTarget(): Promise<string> {
  return ChatWindowTarget();
}

/** The window target is emitted to the chat window only. */
export function listenChatTargetChanged(
  handler: (instanceId: string) => void,
): Promise<UnlistenFn> {
  const cancel = Events.On("chat-target-changed" as never, (event) => {
    if (typeof event.data === "string" && event.data !== "") {
      handler(event.data);
    }
  });
  return Promise.resolve(cancel as UnlistenFn);
}

/** Whether this webview is the standalone chat window. */
export function isChatWindow(): boolean {
  try {
    return window.location.hash.startsWith("#/chat");
  } catch {
    return false;
  }
}

if (import.meta.vitest) {
  const { describe, expect, it } = import.meta.vitest;

  describe("chat stream event validation", () => {
    it("preserves active run snapshots", () => {
      const data = {
        run_id: "run-1",
        content: { type: "bot", message: [{ type: "plain", text: "partial" }] },
      };
      expect(toChatStreamEvent({ type: "run_snapshot", data })).toEqual({
        type: "run_snapshot",
        data,
      });
    });

    it("builds button interaction messages", () => {
      expect(createButtonInteractionMessage("confirm", 42)).toEqual([
        {
          type: "button_interaction",
          callback_data: "confirm",
          source_message_id: 42,
        },
      ]);
      expect(createButtonInteractionMessage("confirm")).toEqual([
        { type: "button_interaction", callback_data: "confirm" },
      ]);
    });
  });
}
