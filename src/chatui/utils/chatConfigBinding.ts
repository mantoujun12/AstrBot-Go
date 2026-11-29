// Ported from AstrBot dashboard (MIT, CodedThemes); see src/chatui/LICENSE.
import { chatPreferences } from "./chatPreferences";

function getFromLocalStorage(key: string, fallback: string): string {
  try {
    if (typeof localStorage === 'undefined') {
      return fallback;
    }
    const value = localStorage.getItem(key);
    return value == null ? fallback : value;
  } catch {
    return fallback;
  }
}

export function getStoredDashboardUsername(): string {
  return getFromLocalStorage('user', '').trim() || 'guest';
}

export function getStoredSelectedChatConfigId(): string {
  return chatPreferences().global.configId?.trim() || 'default';
}

export function setStoredSelectedChatConfigId(configId: string): void {
  chatPreferences((preferences) => { preferences.global.configId = configId; });
}
