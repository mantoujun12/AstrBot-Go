import { describe, expect, it } from "vitest";

import { settingsSectionFromQuery } from "./settingsSections";

describe("settingsSectionFromQuery", () => {
  it("accepts every known section id", () => {
    for (const id of [
      "general",
      "appearance",
      "instances",
      "network",
      "data",
      "about",
    ]) {
      expect(settingsSectionFromQuery(id)).toBe(id);
    }
  });

  it("rejects unknown or malformed values", () => {
    expect(settingsSectionFromQuery("bogus")).toBeNull();
    expect(settingsSectionFromQuery("")).toBeNull();
    expect(settingsSectionFromQuery(undefined)).toBeNull();
    expect(settingsSectionFromQuery(null)).toBeNull();
    expect(settingsSectionFromQuery(42)).toBeNull();
  });

  it("reads the first entry of an array value", () => {
    expect(settingsSectionFromQuery(["network", "data"])).toBe("network");
    expect(settingsSectionFromQuery(["bogus"])).toBeNull();
    expect(settingsSectionFromQuery([])).toBeNull();
  });
});
