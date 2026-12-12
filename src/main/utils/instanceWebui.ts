import type { InstanceStatus } from "../types/launcher";

type WebuiInstance = Pick<
  InstanceStatus,
  "configured_host" | "configured_port" | "state" | "port"
>;

export function normalizeInstanceHost(host: string): string {
  const value = host.trim();
  if (
    value === "" ||
    value === "0.0.0.0" ||
    value === "::" ||
    value === "[::]" ||
    value.toLowerCase() === "localhost"
  ) {
    return "127.0.0.1";
  }
  if (value.includes(":") && !(value.startsWith("[") && value.endsWith("]"))) {
    return `[${value}]`;
  }
  return value;
}

export function instanceWebuiUrl(instance: WebuiInstance): string {
  const host = normalizeInstanceHost(instance.configured_host);
  const port =
    instance.state === "running" ? instance.port : instance.configured_port;
  return `http://${host}:${port}/`;
}

export function instanceWebuiSessionOrigin(instance: WebuiInstance): string | null {
  // The native session bridge only supports loopback. Use the same
  // normalized local host as the iframe and never send tokens to remote HTTP.
  if (normalizeInstanceHost(instance.configured_host) !== "127.0.0.1") {
    return null;
  }
  return new URL(instanceWebuiUrl(instance)).origin;
}
