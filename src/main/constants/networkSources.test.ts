import { describe, expect, it } from "vitest";

import {
  defaultNetworkSourceValues,
  isAccelerationApplied,
  NETWORK_SOURCES,
  recommendedNetworkSourceValues,
  type NetworkSourceKey,
} from "./networkSources";

describe("one-click acceleration state", () => {
  it("recommends the first preset of every source", () => {
    const recommended = recommendedNetworkSourceValues();
    for (const definition of NETWORK_SOURCES) {
      expect(recommended[definition.key]).toBe(
        definition.presets[0]?.value ?? "",
      );
      expect(recommended[definition.key]).not.toBe("");
    }
  });

  it("is on only when every source matches its recommended mirror", () => {
    expect(isAccelerationApplied(recommendedNetworkSourceValues())).toBe(true);
    expect(isAccelerationApplied(defaultNetworkSourceValues())).toBe(false);

    const mixed: Record<NetworkSourceKey, string> = {
      ...recommendedNetworkSourceValues(),
      npm: "",
    };
    expect(isAccelerationApplied(mixed)).toBe(false);

    const custom: Record<NetworkSourceKey, string> = {
      ...recommendedNetworkSourceValues(),
      github: "https://gh.example/",
    };
    expect(isAccelerationApplied(custom)).toBe(false);
  });

  it("ignores whitespace and trailing-slash differences in saved values", () => {
    const stripped = Object.fromEntries(
      Object.entries(recommendedNetworkSourceValues()).map(([key, value]) => [
        key,
        ` ${value.replace(/\/+$/, "")} `,
      ]),
    ) as Record<NetworkSourceKey, string>;
    expect(isAccelerationApplied(stripped)).toBe(true);
  });
});
