import { SaveTrayStyle } from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/configservice.js";
import {
	HideTrayPanel,
	NotifyTrayPanelReady,
	SendTrayPanelAction,
	SetTrayPanelHeight,
	SyncTray,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/trayservice.js";
import { QuitApp } from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/windowservice.js";
import type { TrayStyle } from "../types/launcher";

export type TrayPanelAction =
	| { kind: "settings" }
	| { kind: "instance"; instanceId: string };

export async function saveTrayStyle(trayStyle: TrayStyle): Promise<void> {
	await SaveTrayStyle(trayStyle);
	await SyncTray();
}

export function setTrayPanelHeight(height: number): Promise<void> {
	return SetTrayPanelHeight(height);
}

export function hideTrayPanel(): Promise<void> {
	return HideTrayPanel();
}

/** Reports that the tray panel page finished loading, replaying a queued toggle. */
export function notifyTrayPanelReady(): Promise<void> {
	return NotifyTrayPanelReady();
}

export function quitApp(): Promise<void> {
	QuitApp();
	return Promise.resolve();
}

/** Asks the main window to reveal settings or an instance WebUI tab. */
export function sendTrayPanelAction(action: TrayPanelAction): Promise<void> {
	return SendTrayPanelAction(action as Record<string, unknown>);
}
