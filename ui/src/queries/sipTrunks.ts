import { apiFetch } from "@/queries/utils";

export interface SIPTrunk {
  name: string;
  enabled: boolean;
  inbound_cidrs: string[];
  callback_uri: string;
  callback_number: string;
  smsc: string;
}

const trunks = "/api/v1/sip-trunks";

const path = (name: string) => `${trunks}/${encodeURIComponent(name)}`;

export const listSIPTrunks = () =>
  apiFetch<{ items: SIPTrunk[] }>(trunks).then((r) => r.items);

export const createSIPTrunk = (t: SIPTrunk) =>
  apiFetch<SIPTrunk>(trunks, { method: "POST", body: t });

export const updateSIPTrunk = (t: SIPTrunk) =>
  apiFetch<SIPTrunk>(path(t.name), { method: "PUT", body: t });

export const deleteSIPTrunk = (name: string) =>
  apiFetch<{ message: string }>(path(name), { method: "DELETE" });
