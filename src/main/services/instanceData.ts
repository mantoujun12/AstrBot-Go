import { invoke } from "@tauri-apps/api/core";
import {
  ListInstanceConfigFiles,
  ReadInstanceConfigFile,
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

export function listInstancePersonas(
  instanceId: string,
): Promise<InstancePersona[]> {
  return invoke<InstancePersona[]>("list_instance_personas", { instanceId });
}

export function saveInstancePersonas(
  instanceId: string,
  upserts: InstancePersona[],
  deletes: string[],
): Promise<void> {
  return invoke("save_instance_personas", { instanceId, upserts, deletes });
}

export function listInstanceCronJobs(
  instanceId: string,
): Promise<InstanceCronJob[]> {
  return invoke<InstanceCronJob[]>("list_instance_cron_jobs", { instanceId });
}

export function saveInstanceCronJobs(
  instanceId: string,
  upserts: InstanceCronJobInput[],
  deletes: string[],
): Promise<void> {
  return invoke("save_instance_cron_jobs", { instanceId, upserts, deletes });
}

export function listInstancePersonaFolders(
  instanceId: string,
): Promise<InstancePersonaFolder[]> {
  return invoke<InstancePersonaFolder[]>("list_instance_persona_folders", {
    instanceId,
  });
}

export function listInstanceKnowledgeBases(
  instanceId: string,
): Promise<InstanceKnowledgeBase[]> {
  return invoke<InstanceKnowledgeBase[]>("list_instance_knowledge_bases", {
    instanceId,
  });
}

export function deleteInstanceKnowledgeBase(
  instanceId: string,
  kbId: string,
): Promise<void> {
  return invoke("delete_instance_knowledge_base", { instanceId, kbId });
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
  return invoke("copy_instance_data", { request });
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
