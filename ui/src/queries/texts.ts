import { apiFetch } from "@/queries/utils";

export type Direction = "in" | "out";
export type TextStatus =
  "received" | "incomplete" | "sending" | "sent" | "delivered" | "failed";

export interface Address {
  ton: number;
  npi: number;
  addr: string;
}

export interface TextPart {
  part: number;
  message_id: string;
  status: TextStatus;
  error: string;
}

export interface Text {
  id: number;
  incident_id: string;
  direction: Direction;
  number: string;
  emergency_number: string;
  smsc: string;
  encoding: string;
  text: string;
  status: TextStatus;
  error: string;
  parts: TextPart[];
  created_at: string;
  updated_at: string;
}

export interface TextCounts {
  since: string;
  received: number;
  sent: number;
}

export const listIncidentTexts = (incident: string) =>
  apiFetch<{ items: Text[] }>(
    `/api/v1/texts?incident=${encodeURIComponent(incident)}&limit=500`,
  ).then((r) => r.items);

export interface SendText {
  to: string;
  text: string;
  from?: string;
  incident_id?: string;
}

export const sendText = (t: SendText) =>
  apiFetch<Text>("/api/v1/texts", { method: "POST", body: t });

export const countTexts = () => apiFetch<TextCounts>("/api/v1/texts/counts");
