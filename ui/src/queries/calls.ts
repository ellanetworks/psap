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
  incident_id: string;
  direction: "in" | "out";
  placed_by: string | null;
  end_code: number | null;
  trunk: string;
  service: string;
  callback_of: number | null;
  number: string;
  state: CallState;
  locations: CallLocation[];
  answered_by: string | null;
  answered_at: string | null;
  created_at: string;
  updated_at: string;
  ended_at: string | null;
  cut_off_by: string | null;
  cut_off_at: string | null;
}

export const listIncidentCalls = (incident: string) =>
  apiFetch<{ items: Call[] }>(
    `/api/v1/calls?incident=${encodeURIComponent(incident)}&limit=500`,
  ).then((r) => r.items);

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

export const markCallCutOff = (id: number) =>
  apiFetch<Call>(`/api/v1/calls/${id}/cut-off`, { method: "POST" });

export interface CallCounts {
  start: string;
  end: string;
  received: number;
  ringing: number;
  in_progress: number;
  answered: number;
  answered_within_15s: number;
  answered_within_20s: number;
  abandoned: number;
}

export const countCalls = (range: { start?: string; end?: string } = {}) => {
  const params = new URLSearchParams();
  for (const [k, v] of Object.entries(range)) if (v) params.set(k, v);
  const q = params.toString();
  return apiFetch<CallCounts>(`/api/v1/calls/counts${q ? `?${q}` : ""}`);
};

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

const SERVICE_LABELS: Record<string, string> = {
  "urn:service:sos.ambulance": "Ambulance",
  "urn:service:sos.animal-control": "Animal control",
  "urn:service:sos.fire": "Fire",
  "urn:service:sos.gas": "Gas",
  "urn:service:sos.marine": "Marine",
  "urn:service:sos.mountain": "Mountain rescue",
  "urn:service:sos.physician": "Physician",
  "urn:service:sos.poison": "Poison control",
  "urn:service:sos.police": "Police",
};

export const serviceLabel = (service: string): string | null =>
  SERVICE_LABELS[service.toLowerCase()] ?? null;
