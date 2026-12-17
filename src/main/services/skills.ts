import {
  DeleteInstanceSkill,
  InstallInstanceSkillZip,
  ListInstancePluginSkills,
  ListInstanceSkillFiles,
  ListInstanceSkills,
  ReadInstanceSkillFile,
  SetInstanceSkillEnabled,
  WriteInstanceSkillFile,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/instanceservice.js";
import type {
  InstancePluginSkill,
  InstanceSkill,
  SkillDirEntry,
  SkillFileRequest,
  SkillZipInstall,
} from "../types/skills";

export async function listInstanceSkills(
  instanceId: string,
): Promise<InstanceSkill[]> {
  const rows = await ListInstanceSkills(instanceId);
  return (rows ?? []).map((row) => ({
    name: row.name,
    description: row.description,
    active: row.active,
  }));
}

export async function listInstancePluginSkills(
  instanceId: string,
): Promise<InstancePluginSkill[]> {
  const rows = await ListInstancePluginSkills(instanceId);
  return (rows ?? []).map((row) => ({
    name: row.name,
    description: row.description,
    plugin_name: row.plugin_name,
    builtin: row.builtin,
  }));
}

export async function listInstanceSkillFiles(
  instanceId: string,
  request: SkillFileRequest,
): Promise<SkillDirEntry[]> {
  const rows = await ListInstanceSkillFiles(instanceId, request);
  return (rows ?? []).map((row) => ({
    name: row.name,
    path: row.path,
    is_dir: row.is_dir,
    size: row.size,
  }));
}

export function readInstanceSkillFile(
  instanceId: string,
  request: SkillFileRequest,
): Promise<string> {
  return ReadInstanceSkillFile(instanceId, request);
}

export function writeInstanceSkillFile(
  instanceId: string,
  request: SkillFileRequest,
  content: string,
): Promise<void> {
  return WriteInstanceSkillFile(instanceId, request, content);
}

export function setInstanceSkillEnabled(
  instanceId: string,
  name: string,
  enabled: boolean,
): Promise<void> {
  return SetInstanceSkillEnabled(instanceId, name, enabled);
}

export function deleteInstanceSkill(
  instanceId: string,
  name: string,
): Promise<void> {
  return DeleteInstanceSkill(instanceId, name);
}

export async function installInstanceSkillZip(
  instanceId: string,
  request: SkillZipInstall,
): Promise<string[]> {
  return (await InstallInstanceSkillZip(instanceId, request)) ?? [];
}
