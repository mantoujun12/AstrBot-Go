import { describe, expect, it } from "vitest";
import { CHAT_PREFERENCES_KEY, chatPreferences } from "./chatPreferences";

function createStorage(): Storage {
  const entries = new Map<string, string>();
  return {
    get length() {
      return entries.size;
    },
    clear() {
      entries.clear();
    },
    getItem(key) {
      return entries.get(key) ?? null;
    },
    key(index) {
      return [...entries.keys()][index] ?? null;
    },
    removeItem(key) {
      entries.delete(key);
    },
    setItem(key, value) {
      entries.set(key, String(value));
    },
  };
}

describe("chatPreferences", () => {
  it("persists updates and accumulates them without a stored username", () => {
    const storage = createStorage();

    chatPreferences((preferences) => {
      preferences.global.draft = "hello";
      preferences.global.provider = {
        providerId: "provider-1",
        modelName: "model-1",
      };
      preferences.global.configId = "profile-1";
      preferences.sessions["session-1"] = { draft: "per-session" };
    }, storage);

    expect(JSON.parse(storage.getItem(CHAT_PREFERENCES_KEY) || "null")).toEqual(
      {
        version: 1,
        users: {
          guest: {
            global: {
              draft: "hello",
              provider: { providerId: "provider-1", modelName: "model-1" },
              configId: "profile-1",
            },
            sessions: { "session-1": { draft: "per-session" } },
          },
        },
      },
    );

    const reloaded = chatPreferences(undefined, storage);
    expect(reloaded.global.draft).toBe("hello");
    expect(reloaded.global.provider).toEqual({
      providerId: "provider-1",
      modelName: "model-1",
    });
    expect(reloaded.global.configId).toBe("profile-1");
    expect(reloaded.sessions["session-1"]?.draft).toBe("per-session");

    chatPreferences((preferences) => {
      preferences.global.draft = "hello again";
      preferences.sessions["session-2"] = { draft: "second session" };
    }, storage);

    const accumulated = chatPreferences(undefined, storage);
    expect(accumulated.global.draft).toBe("hello again");
    expect(accumulated.global.provider).toEqual({
      providerId: "provider-1",
      modelName: "model-1",
    });
    expect(accumulated.global.configId).toBe("profile-1");
    expect(accumulated.sessions["session-1"]?.draft).toBe("per-session");
    expect(accumulated.sessions["session-2"]?.draft).toBe("second session");
  });
});
