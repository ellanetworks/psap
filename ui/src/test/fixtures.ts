import type { Incident } from "@/queries/incidents";

export const incidentURN = (unique: string) =>
  `urn:emergency:uid:incidentid:${unique}:psap.example.org`;

export const incidentAPI = (id: string, rest = "") =>
  `/api/v1/incidents/${encodeURIComponent(id)}${rest}`;

export const page = <T>(
  items: T[],
  extra: { page?: number; per_page?: number; total_count?: number } = {},
) => ({
  items,
  page: extra.page ?? 1,
  per_page: extra.per_page ?? 25,
  total_count: extra.total_count ?? items.length,
});

export const incident: Incident = {
  id: incidentURN("01KBN3W2D0ABCDEFGHJKMNPQRS"),
  state: "open",
  merged_into: null,
  closed_by: null,
  numbers: ["+15555550100"],
  calls: 2,
  texts: 1,
  ringing: false,
  live: false,
  last_call: "abandoned",
  created_at: "2026-12-01T10:00:00Z",
  updated_at: "2026-12-01T10:05:00Z",
  last_activity_at: "2026-12-01T10:05:00Z",
  closed_at: null,
  location: null,
  caller_location: null,
  type: null,
  type_label: null,
  disposition: null,
  disposition_label: null,
};
