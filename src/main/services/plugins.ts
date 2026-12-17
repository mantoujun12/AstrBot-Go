import {
  FetchPluginMarket,
  InstallInstancePlugin,
  ListInstancePlugins,
  SetInstancePluginEnabled,
  UninstallInstancePlugin,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/instanceservice.js";
import type {
  InstancePlugin,
  PluginInstallRequest,
  PluginMarketPage,
} from "../types/plugins";

export async function fetchPluginMarket(
  page: number,
  pageSize: number,
  search?: string,
  category?: string,
  sort?: string,
): Promise<PluginMarketPage> {
  const result = await FetchPluginMarket(
    page,
    pageSize,
    search ?? null,
    category ?? null,
    sort ?? null,
  );
  const categoryCounts: Record<string, number> = {};
  for (const [key, value] of Object.entries(result.category_counts ?? {})) {
    if (typeof value === "number") {
      categoryCounts[key] = value;
    }
  }
  return {
    categories: (result.categories ?? []).map((item) => ({
      id: item.id,
      name: item.name,
      icon: item.icon,
    })),
    category_counts: categoryCounts,
    items: (result.items ?? []).map((item) => ({
      plugin_id: item.plugin_id,
      author: item.author,
      name: item.name,
      display_name: item.display_name,
      description: item.description,
      repository_url: item.repository_url,
      download_url: item.download_url,
      logo_url: item.logo_url,
      tags: item.tags ?? [],
      category: item.category,
      astrbot_version: item.astrbot_version,
      official: item.official,
      pinned: item.pinned,
      downloads: item.downloads,
      github_stars: item.github_stars,
      latest_version: item.latest_version,
      updated_at: item.updated_at,
    })),
    page: result.page,
    page_size: result.page_size,
    total: result.total,
  };
}

export async function listInstancePlugins(
  instanceId: string,
): Promise<InstancePlugin[]> {
  const rows = await ListInstancePlugins(instanceId);
  return (rows ?? []).map((row) => ({
    dir_name: row.dir_name,
    name: row.name,
    author: row.author,
    version: row.version,
    desc: row.desc,
    repo: row.repo,
    astrbot_version: row.astrbot_version,
    enabled: row.enabled,
    has_metadata: row.has_metadata,
  }));
}

export function installInstancePlugin(
  instanceId: string,
  request: PluginInstallRequest,
): Promise<InstancePlugin> {
  return InstallInstancePlugin(instanceId, request);
}

export function setInstancePluginEnabled(
  instanceId: string,
  dirName: string,
  enabled: boolean,
): Promise<void> {
  return SetInstancePluginEnabled(instanceId, dirName, enabled);
}

export function uninstallInstancePlugin(
  instanceId: string,
  dirName: string,
  deleteConfig: boolean,
  deleteData: boolean,
): Promise<void> {
  return UninstallInstancePlugin(instanceId, dirName, deleteConfig, deleteData);
}
