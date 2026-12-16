import type { ProxySettings } from "./config";
import {
  NetworkSourceKind as BackendNetworkSourceKind,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/network/models.js";
import {
  ProbeStage as BackendProbeStage,
  type ProbeResult,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/net/models.js";
import {
  TestHttpProxy,
  TestNetworkSource,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/networkservice.js";

export type NetworkSourceKind =
  | "github"
  | "pypi"
  | "nodejs"
  | "npm"
  | "python"
  | "uv";

export type NetworkProbeStage = "both" | "latency" | "speed";

export interface NetworkProbeResult {
  latency_ms: number;
  speed_bps: number | null;
  bytes: number;
}

// The backend prefers binding enums while the domain keeps string unions,
// so the kind and stage cross the one boundary allowed to adapt them.

export function testNetworkSource(
  kind: NetworkSourceKind,
  value: string,
  stage: NetworkProbeStage = "both",
): Promise<NetworkProbeResult> {
  return TestNetworkSource(
    kind as BackendNetworkSourceKind,
    value,
    stage as BackendProbeStage,
  ).then(toProbeResult);
}

export function testHttpProxy(
  input: ProxySettings,
): Promise<NetworkProbeResult> {
  return TestHttpProxy(
    input.proxyUrl,
    input.proxyPort,
    input.proxyUsername,
    input.proxyPassword,
  ).then(toProbeResult);
}

function toProbeResult(result: ProbeResult): NetworkProbeResult {
  return {
    latency_ms: result.latency_ms,
    speed_bps: result.speed_bps,
    bytes: result.bytes,
  };
}
