import type { AMLReport } from "@/queries/aml";
import type { CallLocation, CallState, Shape } from "@/queries/calls";
import { apiFetch } from "@/queries/utils";

export type IncidentState = "open" | "closed" | "merged";

export type CivicElement = { name: string; value: string };

export interface LocationSource {
  kind: "manual" | "call" | "aml";
  call_id?: number;
  index?: number;
  aml_id?: number;
}

export interface EmergencyLocation {
  shape: Shape | null;
  civic: CivicElement[];
  method: string;
  verified: boolean;
  source: LocationSource;
  set_by: string;
  set_at: string;
}

export interface CallerLocation {
  source: "aml" | "call";
  id: number;
  at: string;
  location: CallLocation;
}

export interface SetLocation {
  shape: Shape | null;
  civic: CivicElement[];
  verified: boolean;
  source: LocationSource;
}

export interface Incident {
  id: string;
  state: IncidentState;
  merged_into: string | null;
  closed_by: string | null;
  numbers: string[];
  calls: number;
  texts: number;
  ringing: boolean;
  live: boolean;
  last_call: CallState | null;
  created_at: string;
  updated_at: string;
  last_activity_at: string;
  closed_at: string | null;
  location: EmergencyLocation | null;
  caller_location: CallerLocation | null;
  type: string | null;
  type_label: string | null;
  disposition: string | null;
  disposition_label: string | null;
}

export interface IncidentCode {
  code: string;
  label: string;
}

export interface IncidentCodes {
  types: IncidentCode[];
  dispositions: IncidentCode[];
}

export type EntryKind = "type" | "location" | "closed" | "reopened" | "merged";

export interface Entry {
  kind: EntryKind;
  actor: string | null;
  code: string | null;
  label: string | null;
  incident: string | null;
  location: EmergencyLocation | null;
  created_at: string;
}

export interface IncidentCounts {
  open: number;
  active: number;
}

export interface Retention {
  max_age_days: number;
}

export interface IncidentQuery {
  state?: IncidentState;
  number?: string;
  q?: string;
  start?: string;
  end?: string;
}

export const listIncidents = (query: IncidentQuery = {}) => {
  const params = new URLSearchParams({ order: "desc", limit: "500" });
  for (const [k, v] of Object.entries(query)) if (v) params.set(k, v);
  return apiFetch<{ items: Incident[] }>(
    `/api/v1/incidents?${params.toString()}`,
  ).then((r) => r.items);
};

export const getIncident = (id: string) =>
  apiFetch<Incident>(`/api/v1/incidents/${encodeURIComponent(id)}`);

export const incidentPath = (id: string) =>
  `/incidents/${encodeURIComponent(id)}`;

export const shortId = (id: string) => {
  const parts = id.split(":");
  const unique = parts.length >= 6 ? parts[4] : id;
  return unique.slice(-8).toUpperCase();
};

export const closeIncident = (
  id: string,
  close: { disposition: string; note?: string },
) =>
  apiFetch<Incident>(`/api/v1/incidents/${encodeURIComponent(id)}/close`, {
    method: "POST",
    body: close,
  });

export const getIncidentCodes = () =>
  apiFetch<IncidentCodes>("/api/v1/incidents/codes");

export const setIncidentType = (id: string, type: string) =>
  apiFetch<Incident>(`/api/v1/incidents/${encodeURIComponent(id)}/type`, {
    method: "PUT",
    body: { type },
  });

export const listIncidentEntries = (id: string) =>
  apiFetch<{ items: Entry[] }>(
    `/api/v1/incidents/${encodeURIComponent(id)}/entries`,
  ).then((r) => r.items);

export const createIncident = (number: string) =>
  apiFetch<Incident>("/api/v1/incidents", {
    method: "POST",
    body: number ? { number } : {},
  });

export const callFromIncident = (id: string, number: string, sdp: string) =>
  apiFetch<{ id: number; sdp: string }>(
    `/api/v1/incidents/${encodeURIComponent(id)}/call`,
    { method: "POST", body: { number, sdp } },
  );

export const reopenIncident = (id: string) =>
  apiFetch<Incident>(`/api/v1/incidents/${encodeURIComponent(id)}/reopen`, {
    method: "POST",
  });

export const mergeIncident = (id: string, other: string) =>
  apiFetch<Incident>(`/api/v1/incidents/${encodeURIComponent(id)}/merge`, {
    method: "POST",
    body: { with: other },
  });

export const olderIncident = (a: Incident, b: Incident): Incident => {
  const t = Date.parse(a.created_at) - Date.parse(b.created_at);
  return t < 0 || (t === 0 && a.id < b.id) ? a : b;
};

export const countIncidents = () =>
  apiFetch<IncidentCounts>("/api/v1/incidents/counts");

export const listIncidentAML = (id: string) =>
  apiFetch<{ items: AMLReport[] }>(
    `/api/v1/incidents/${encodeURIComponent(id)}/aml`,
  ).then((r) => r.items);

export const getRetention = () =>
  apiFetch<Retention>("/api/v1/incidents/retention");

export const updateRetention = (days: number) =>
  apiFetch<Retention>("/api/v1/incidents/retention", {
    method: "PUT",
    body: { max_age_days: days },
  });

export function incidentStatus(i: Incident): "Open" | "Closed" | "Merged" {
  if (i.state === "open") return "Open";
  return i.state === "merged" ? "Merged" : "Closed";
}

export const STATUS_COLORS = {
  Open: "info",
  Merged: "default",
  Closed: "default",
} as const;

export function incidentCall(i: Incident): "Ringing" | "In progress" | null {
  if (i.ringing) return "Ringing";
  if (i.live) return "In progress";
  return null;
}

export const CALL_COLORS = {
  Ringing: "error",
  "In progress": "success",
} as const;

export const MAX_NOTE_LENGTH = 4000;

export interface Note {
  id: number;
  author: string;
  text: string;
  created_at: string;
}

export const listIncidentNotes = (id: string) =>
  apiFetch<{ items: Note[] }>(
    `/api/v1/incidents/${encodeURIComponent(id)}/notes`,
  ).then((r) => r.items);

export const addIncidentNote = (id: string, text: string) =>
  apiFetch<Note>(`/api/v1/incidents/${encodeURIComponent(id)}/notes`, {
    method: "POST",
    body: { text },
  });

export const setIncidentLocation = (id: string, l: SetLocation) =>
  apiFetch<Incident>(`/api/v1/incidents/${encodeURIComponent(id)}/location`, {
    method: "PUT",
    body: l,
  });

export const clearIncidentLocation = (id: string) =>
  apiFetch<Incident>(`/api/v1/incidents/${encodeURIComponent(id)}/location`, {
    method: "DELETE",
  });
