import { apiFetch } from "@/queries/utils";

export type Direction = "in" | "out";
export type TextStatus =
  "received" | "incomplete" | "sending" | "sent" | "delivered" | "failed";

export interface Address {
  ton: number;
  npi: number;
  addr: string;
}

export interface PDU {
  command: "deliver_sm" | "submit_sm";
  source: Address;
  destination: Address;
  esm_class: number;
  protocol_id: number;
  priority_flag: number;
  registered_delivery: number;
  data_coding: number;
  user_data: string;
  user_message_reference: number | null;
  sar_msg_ref_num: number | null;
  sar_total_segments: number | null;
  sar_segment_seqnum: number | null;
  source_port: number | null;
  destination_port: number | null;
  peer: string;
  message_id: string;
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
  account: "texts" | "aml";
  encoding: string;
  text: string;
  status: TextStatus;
  error: string;
  parts: TextPart[];
  pdus: PDU[];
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
    `/api/v1/texts?account=texts&limit=500&msisdn=${encodeURIComponent(msisdn)}`,
  ).then((r) => r.items);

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

const GSM7 =
  "@£$¥èéùìòÇ\nØø\rÅåΔ_ΦΓΛΩΠΨΣΘΞ\u001bÆæßÉ !\"#¤%&'()*+,-./0123456789:;<=>?" +
  "¡ABCDEFGHIJKLMNOPQRSTUVWXYZÄÖÑÜ§¿abcdefghijklmnopqrstuvwxyzäöñüà";
const GSM7_EXTENSION = "\f^{}\\[~]|€";

export function textSize(text: string): {
  encoding: "GSM 7-bit" | "UCS-2";
  units: number;
  parts: number;
} {
  let septets = 0;
  let gsm7 = true;
  for (const ch of text) {
    if (GSM7_EXTENSION.includes(ch)) {
      septets += 2;
    } else if (GSM7.includes(ch) && ch !== "\u001b") {
      septets += 1;
    } else {
      gsm7 = false;
      break;
    }
  }
  if (gsm7) {
    return {
      encoding: "GSM 7-bit",
      units: septets,
      parts: septets <= 160 ? 1 : Math.ceil(septets / 153),
    };
  }
  let units = 0;
  for (const ch of text) units += ch.length;
  return {
    encoding: "UCS-2",
    units,
    parts: units <= 70 ? 1 : Math.ceil(units / 67),
  };
}
