import { apiFetch, withQuery } from "@/queries/utils";
import type { RoleID } from "@/queries/users";

export type QueueKind = "call" | "text" | "abandoned" | "cut_off";

export interface QueueItem {
  kind: QueueKind;
  incident_id: string;
  call_id: number | null;
  text_id: number | null;
  number: string;
  service: string;
  text: string;
  located: boolean;
  waiting_since: string;
}

export interface Queue {
  version: number;
  now: string;
  warning_after_seconds: number;
  available: number;
  items: QueueItem[];
  abandoned: QueueItem[];
}

export interface QueueSettings {
  warning_after_seconds: number;
}

export interface CallTaker {
  email: string;
  role_id: RoleID;
  online: boolean;
  available: boolean;
  call: { id: number; incident_id: string; number: string } | null;
}

export const getQueue = (
  version?: number,
  wait?: number,
  signal?: AbortSignal,
) => apiFetch<Queue>(withQuery("/api/v1/queue", { version, wait }), { signal });

export const getQueueSettings = () =>
  apiFetch<QueueSettings>("/api/v1/queue/settings");

export const updateQueueSettings = (s: QueueSettings) =>
  apiFetch<QueueSettings>("/api/v1/queue/settings", {
    method: "PUT",
    body: s,
  });

export const listCallTakers = () =>
  apiFetch<{ items: CallTaker[] }>("/api/v1/call-takers");

export const queueKey = (item: QueueItem) =>
  `${item.kind}:${item.call_id ?? item.text_id ?? item.incident_id}`;
