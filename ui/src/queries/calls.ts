import type { AMLReport } from "@/queries/aml";
import type { Retention } from "@/queries/texts";
import { apiFetch } from "@/queries/utils";

export type CallState =
  | "ringing"
  | "calling"
  | "answered"
  | "abandoned"
  | "unanswered"
  | "failed"
  | "ended";

export interface Position {
  latitude: number;
  longitude: number;
  altitude?: number;
}

export interface Shape {
  type:
    | "Point"
    | "Polygon"
    | "Circle"
    | "Ellipse"
    | "ArcBand"
    | "Sphere"
    | "Ellipsoid"
    | "Prism";
  positions: Position[];
  radius?: number;
  inner_radius?: number;
  outer_radius?: number;
  semi_major_axis?: number;
  semi_minor_axis?: number;
  vertical_axis?: number;
  orientation?: number;
  start_angle?: number;
  opening_angle?: number;
  height?: number;
}

export interface CallLocation {
  shape?: Shape;
  civic?: { name: string; value: string }[];
  lang?: string;
  method?: string;
  provided_by?: string;
  confidence?: number;
  confidence_unknown?: boolean;
  timestamp?: string;
  reference?: string;
  loc_src?: string;
}

export interface Call {
  id: number;
  direction: "in" | "out";
  callback_of: number | null;
  placed_by: string | null;
  end_code: number | null;
  trunk: string;
  service: string;
  callback: string;
  state: CallState;
  locations: CallLocation[];
  answered_by: string | null;
  answered_at: string | null;
  created_at: string;
  updated_at: string;
  ended_at: string | null;
}

export const listCalls = () =>
  apiFetch<{ items: Call[] }>("/api/v1/calls?order=desc&limit=500").then(
    (r) => r.items,
  );

export const getCall = (id: string) =>
  apiFetch<Call>(`/api/v1/calls/${encodeURIComponent(id)}`);

export const answerCall = (id: number, sdp: string) =>
  apiFetch<{ sdp: string }>(`/api/v1/calls/${id}/answer`, {
    method: "POST",
    body: { sdp },
  }).then((r) => r.sdp);

export const callBack = (id: number, sdp: string) =>
  apiFetch<{ id: number; sdp: string }>(`/api/v1/calls/${id}/callback`, {
    method: "POST",
    body: { sdp },
  });

export const hangUpCall = (id: number) =>
  apiFetch<void>(`/api/v1/calls/${id}/hangup`, { method: "POST" });

export interface CallCounts {
  since: string;
  received: number;
  ringing: number;
  abandoned: number;
}

export const countCalls = () => apiFetch<CallCounts>("/api/v1/calls/counts");

export const getCallRetention = () =>
  apiFetch<Retention>("/api/v1/calls/retention");

export const updateCallRetention = (days: number) =>
  apiFetch<Retention>("/api/v1/calls/retention", {
    method: "PUT",
    body: { max_age_days: days },
  });

export const STATE_LABELS: Record<CallState, string> = {
  ringing: "Ringing",
  calling: "Calling",
  answered: "Answered",
  abandoned: "Abandoned",
  unanswered: "Not answered",
  failed: "Failed",
  ended: "Ended",
};

export const isLive = (c: Call) =>
  c.state === "ringing" || c.state === "calling" || c.state === "answered";

export const listCallAML = (id: string) =>
  apiFetch<{ items: AMLReport[] }>(
    `/api/v1/calls/${encodeURIComponent(id)}/aml`,
  ).then((r) => r.items);
