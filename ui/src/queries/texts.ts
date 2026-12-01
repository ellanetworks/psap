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
  direction: Direction;
  msisdn: string;
  number: string;
  smsc: string;
  encoding: string;
  text: string;
  status: TextStatus;
  error: string;
  parts: TextPart[];
  created_at: string;
  updated_at: string;
}

export interface Conversation {
  msisdn: string;
  number: string;
  smsc: string;
  texts: number;
  last: {
    id: number;
    direction: Direction;
    text: string;
    status: TextStatus;
    created_at: string;
  };
}

export interface TextCounts {
  since: string;
  received: number;
  sent: number;
}

export interface Retention {
  max_age_days: number;
}

export const listConversations = () =>
  apiFetch<{ items: Conversation[] }>("/api/v1/texts/conversations").then(
    (r) => r.items,
  );

export const listConversationTexts = (msisdn: string) =>
  apiFetch<{ items: Text[] }>(
    `/api/v1/texts?order=desc&limit=500&msisdn=${encodeURIComponent(msisdn)}`,
  ).then((r) => r.items.reverse());

export const sendText = (to: string, text: string, from?: string) =>
  apiFetch<Text>("/api/v1/texts", {
    method: "POST",
    body: from ? { to, from, text } : { to, text },
  });

export const countTexts = () => apiFetch<TextCounts>("/api/v1/texts/counts");

export const getTextRetention = () =>
  apiFetch<Retention>("/api/v1/texts/retention");

export const updateTextRetention = (days: number) =>
  apiFetch<Retention>("/api/v1/texts/retention", {
    method: "PUT",
    body: { max_age_days: days },
  });
