import { describe, expect, it } from "vitest";

import { CHAT_PREFERENCES_KEY, chatPreferences } from "./chatPreferences";

function createStorage(): Storage {
  const entries = new Map<string, string>();
  return {
    get length() {
      return entries.size;
    },
    clear: () => entries.clear(),
    getItem: (key) => entries.get(key) ?? null,
    key: (index) => Array.from(entries.keys())[index] ?? null,
    removeItem: (key) => {
      entries.delete(key);
    },
    setItem: (key, value) => {
      entries.set(key, String(value));
    },
  };
}

describe("chatPreferences", () => {
  it("persists updates without a stored user key and reloads them", () => {
    const storage = createStorage();

    chatPreferences((preferences) => {
      preferences.global.draft = "hello";
      preferences.global.provider = { providerId: "p1", modelName: "m1" };
      preferences.global.configId = "cfg-1";
      preferences.sessions["session-1"] = { draft: "draft-1" };
    }, storage);

    expect(storage.getItem("user")).toBeNull();
    expect(storage.getItem(CHAT_PREFERENCES_KEY)).not.toBeNull();

    const reloaded = chatPreferences(undefined, storage);
    expect(reloaded.global.draft).toBe("hello");
    expect(reloaded.global.provider).toEqual({
      providerId: "p1",
      modelName: "m1",
    });
    expect(reloaded.global.configId).toBe("cfg-1");
    expect(reloaded.sessions["session-1"]?.draft).toBe("draft-1");

    chatPreferences((preferences) => {
      preferences.global.configId = "cfg-2";
      preferences.sessions["session-2"] = { draft: "draft-2" };
    }, storage);

    const updated = chatPreferences(undefined, storage);
    expect(updated.global.configId).toBe("cfg-2");
    expect(updated.global.draft).toBe("hello");
    expect(updated.sessions["session-1"]?.draft).toBe("draft-1");
    expect(updated.sessions["session-2"]?.draft).toBe("draft-2");
  });
});
