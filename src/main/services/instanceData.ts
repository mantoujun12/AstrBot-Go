import {
  CopyInstanceData,
  DeleteInstanceKnowledgeBase,
  ListInstanceConfigFiles,
  ListInstanceCronJobs,
  ListInstanceKnowledgeBases,
  ListInstancePersonaFolders,
  ListInstancePersonas,
  ReadInstanceConfigFile,
  SaveInstanceCronJobs,
  SaveInstancePersonas,
  WriteInstanceConfigFile,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/instanceservice.js";
import type {
  CopyInstanceDataRequest,
  InstanceConfigFile,
  InstanceCronJob,
  InstanceCronJobInput,
  InstanceKnowledgeBase,
  InstancePersona,
  InstancePersonaFolder,
} from "../types/instanceData";

export async function listInstancePersonas(
  instanceId: string,
): Promise<InstancePersona[]> {
  const rows = await ListInstancePersonas(instanceId);
  return (rows ?? []).map((row) => ({
    persona_id: row.persona_id,
    system_prompt: row.system_prompt,
    begin_dialogs: row.begin_dialogs ?? [],
    tools: row.tools,
    skills: row.skills,
    custom_error_message: row.custom_error_message,
    folder_id: row.folder_id,
    sort_order: row.sort_order,
  }));
}

export function saveInstancePersonas(
  instanceId: string,
  upserts: InstancePersona[],
  deletes: string[],
): Promise<void> {
  return SaveInstancePersonas(instanceId, upserts, deletes);
}

export async function listInstanceCronJobs(
  instanceId: string,
): Promise<InstanceCronJob[]> {
  const rows = await ListInstanceCronJobs(instanceId);
  return (rows ?? []).map((row) => ({
    job_id: row.job_id,
    name: row.name,
    description: row.description,
    job_type: row.job_type as InstanceCronJob["job_type"],
    cron_expression: row.cron_expression,
    timezone: row.timezone,
    payload: { ...(row.payload ?? {}) },
    enabled: row.enabled,
    persistent: row.persistent,
    run_once: row.run_once,
    status: row.status,
    last_run_at: row.last_run_at,
    next_run_time: row.next_run_time,
    last_error: row.last_error,
  }));
}

export function saveInstanceCronJobs(
  instanceId: string,
  upserts: InstanceCronJobInput[],
  deletes: string[],
): Promise<void> {
  return SaveInstanceCronJobs(
    instanceId,
    upserts.map((job) => ({
      ...job,
      status: null,
      last_run_at: null,
      next_run_time: null,
      last_error: null,
    })),
    deletes,
  );
}

export async function listInstancePersonaFolders(
  instanceId: string,
): Promise<InstancePersonaFolder[]> {
  const rows = await ListInstancePersonaFolders(instanceId);
  return (rows ?? []).map((row) => ({
    folder_id: row.folder_id,
    name: row.name,
    parent_id: row.parent_id,
    description: row.description,
    sort_order: row.sort_order,
  }));
}

export async function listInstanceKnowledgeBases(
  instanceId: string,
): Promise<InstanceKnowledgeBase[]> {
  const rows = await ListInstanceKnowledgeBases(instanceId);
  return (rows ?? []).map((row) => ({
    kb_id: row.kb_id,
    name: row.name,
    description: row.description,
    emoji: row.emoji,
    doc_count: row.doc_count,
    chunk_count: row.chunk_count,
    size_bytes: row.size_bytes,
  }));
}

export function deleteInstanceKnowledgeBase(
  instanceId: string,
  kbId: string,
): Promise<void> {
  return DeleteInstanceKnowledgeBase(instanceId, kbId);
}

export function listInstanceConfigFiles(
  instanceId: string,
): Promise<InstanceConfigFile[]> {
  return ListInstanceConfigFiles(instanceId).then((files) => files ?? []);
}

export function readInstanceConfigFile(
  instanceId: string,
  name: string,
): Promise<string> {
  return ReadInstanceConfigFile(instanceId, name);
}

export function writeInstanceConfigFile(
  instanceId: string,
  name: string,
  content: string,
): Promise<void> {
  return WriteInstanceConfigFile(instanceId, name, content);
}

export function copyInstanceData(
  request: CopyInstanceDataRequest,
): Promise<void> {
  return CopyInstanceData(request);
}

/**
 * The backend marks a missing data_v4.db with a structured `reason` field
 * (mirroring `missing_file`), so detect it without parsing the detail text.
 */
export function isDataV4Missing(error: unknown): boolean {
  if (typeof error !== "object" || error === null) {
    return false;
  }
  const payload = (error as { payload?: unknown }).payload;
  return (
    typeof payload === "object" &&
    payload !== null &&
    (payload as Record<string, unknown>).reason === "data_v4_missing"
  );
}

/**
 * A read failed because the config file does not exist yet (AstrBot creates
 * some files on first run) rather than because of a real failure.
 */
export function isConfigFileMissing(error: unknown): boolean {
  if (typeof error !== "object" || error === null) {
    return false;
  }
  const payload = (error as { payload?: unknown }).payload;
  return typeof payload === "object" && payload !== null && "missing_file" in payload;
}

// In-source tests, stripped from the production bundle by the
// `import.meta.vitest` define in vite.config.ts.
if (import.meta.vitest) {
  const { describe, expect, it } = import.meta.vitest;

  describe("isDataV4Missing", () => {
    it("detects the structured reason marker", () => {
      expect(
        isDataV4Missing({
          code: 2001,
          payload: { reason: "data_v4_missing", detail: "data_v4.db was not found" },
        }),
      ).toBe(true);
    });

    it("rejects unrelated errors and plain text matches", () => {
      expect(isDataV4Missing({ code: 2001, payload: { detail: "data_v4.db" } })).toBe(
        false,
      );
      expect(isDataV4Missing({ code: 2002, payload: { reason: "locked" } })).toBe(false);
      expect(isDataV4Missing(new Error("data_v4.db"))).toBe(false);
      expect(isDataV4Missing(null)).toBe(false);
      expect(isDataV4Missing("data_v4_missing")).toBe(false);
    });
  });
}
