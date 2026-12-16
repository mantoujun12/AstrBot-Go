import {
  GetInstanceResourceHistory,
  GetResourceAlertThreshold,
  SetResourceAlertThreshold,
} from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/instanceservice.js";
import type {
  ResourceAlertThreshold,
  ResourceSample,
} from "../types/launcher";

export function getInstanceResourceHistory(
  instanceId: string,
): Promise<ResourceSample[]> {
  return GetInstanceResourceHistory(instanceId).then((history) => history ?? []);
}

export function getResourceAlertThreshold(
  instanceId: string,
): Promise<ResourceAlertThreshold> {
  return GetResourceAlertThreshold(instanceId);
}

export function setResourceAlertThreshold(
  instanceId: string,
  thresholds: ResourceAlertThreshold,
): Promise<void> {
  return SetResourceAlertThreshold(instanceId, thresholds);
}
