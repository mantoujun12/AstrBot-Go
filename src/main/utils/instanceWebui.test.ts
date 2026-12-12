import { describe, expect, it } from "vitest";
import { instanceWebuiSessionOrigin, instanceWebuiUrl } from "./instanceWebui";

const liveInstance = {
  state: "running",
  port: 80,
  configured_port: 6185,
} as const;

describe("instanceWebuiSessionOrigin", () => {
  it.each(["example.org", "192.168.1.2", "2001:db8::1", "127.0.0.1.example.org"])(
    "withholds automatic sign-in for %s",
    (configured_host) => {
      expect(instanceWebuiSessionOrigin({ ...liveInstance, configured_host })).toBeNull();
    },
  );

  it.each(["127.0.0.1", "localhost", "0.0.0.0", "::"])(
    "uses the iframe's canonical loopback origin and live port for %s",
    (configured_host) => {
      const instance = { ...liveInstance, configured_host };
      expect(instanceWebuiSessionOrigin(instance)).toBe("http://127.0.0.1");
      expect(instanceWebuiSessionOrigin(instance)).toBe(new URL(instanceWebuiUrl(instance)).origin);
    },
  );
});
