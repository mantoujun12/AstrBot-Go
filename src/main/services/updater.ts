import { Events } from "@wailsio/runtime";

type UnlistenFn = () => void;
import {
	CheckLauncherUpdate,
	DownloadLauncherUpdate,
	InstallLauncherUpdate,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/updaterservice.js";

export interface LauncherUpdateInfo {
	supported: boolean;
	available: boolean;
	current_version: string;
	latest_version: string;
	notes: string | null;
	published_at: string | null;
}

export interface LauncherUpdateProgress {
	downloaded: number;
	total: number | null;
	progress: number | null;
	speed: number | null;
}

function isRecord(value: unknown): value is Record<string, unknown> {
	return typeof value === "object" && value !== null && !Array.isArray(value);
}

export function isLauncherUpdateInfo(value: unknown): value is LauncherUpdateInfo {
	if (!isRecord(value)) return false;
	return (
		typeof value.supported === "boolean" &&
		typeof value.available === "boolean" &&
		typeof value.current_version === "string" &&
		typeof value.latest_version === "string" &&
		(value.notes === null || typeof value.notes === "string") &&
		(value.published_at === null || typeof value.published_at === "string")
	);
}

function isUpdateProgress(value: unknown): value is LauncherUpdateProgress {
	if (!isRecord(value)) return false;
	return (
		typeof value.downloaded === "number" &&
		Number.isFinite(value.downloaded) &&
		(value.total === null || (typeof value.total === "number" && Number.isFinite(value.total))) &&
		(value.progress === null || (typeof value.progress === "number" && Number.isFinite(value.progress))) &&
		(value.speed === null || (typeof value.speed === "number" && Number.isFinite(value.speed)))
	);
}

async function toInfo(value: unknown): Promise<LauncherUpdateInfo> {
	if (!isLauncherUpdateInfo(value)) throw new Error("Received invalid launcher update information");
	return value;
}

export function checkLauncherUpdate(): Promise<LauncherUpdateInfo> {
	return CheckLauncherUpdate().then(toInfo);
}

export function downloadLauncherUpdate(): Promise<LauncherUpdateInfo> {
	return DownloadLauncherUpdate().then(toInfo);
}

export function installLauncherUpdate(): Promise<void> {
	return InstallLauncherUpdate();
}

export function listenLauncherUpdateProgress(
	handler: (progress: LauncherUpdateProgress) => void,
): Promise<UnlistenFn> {
	const cancel = Events.On("launcher-update-progress" as never, (event) => {
		if (isUpdateProgress(event.data)) handler(event.data);
	});
	return Promise.resolve(cancel as unknown as UnlistenFn);
}
