import { apiFetch } from "@/queries/utils";

export type SessionStatus = "connecting" | "bound" | "disconnected";
export type AccountKind = "texts" | "aml";

export interface Account {
  system_id: string;
  password: string;
}

export interface TLS {
  enabled: boolean;
  server_name: string;
  ca_certificate: string;
  certificate: string;
  key: string;
  insecure_skip_verify: boolean;
}

export interface Session {
  account: AccountKind;
  address: string;
  status: SessionStatus;
  since: string;
  smsc_system_id: string;
  last_error: string;
  last_error_at: string | null;
  next_attempt: string | null;
}

export interface SMSC {
  name: string;
  enabled: boolean;
  addresses: string[];
  texts: Account;
  aml: Account | null;
  tls: TLS;
  sessions: Session[];
  created_at: string;
}

export type SMSCParams = Omit<SMSC, "sessions" | "created_at">;

export const NO_TLS: TLS = {
  enabled: false,
  server_name: "",
  ca_certificate: "",
  certificate: "",
  key: "",
  insecure_skip_verify: false,
};

export const ACCOUNT_LABELS: Record<AccountKind, string> = {
  texts: "Texts",
  aml: "AML",
};

export type SMSCStatus =
  "disabled" | "bound" | "partly_bound" | "connecting" | "disconnected";

export function smscStatus(s: SMSC): SMSCStatus {
  if (!s.enabled) return "disabled";
  const bound = s.sessions.filter((x) => x.status === "bound").length;
  if (s.sessions.length > 0 && bound === s.sessions.length) return "bound";
  if (bound > 0) return "partly_bound";
  if (s.sessions.some((x) => x.status === "connecting")) return "connecting";
  return "disconnected";
}

const smscs = "/api/v1/smscs";

const path = (name: string) => `${smscs}/${encodeURIComponent(name)}`;

export const listSMSCs = () =>
  apiFetch<{ items: SMSC[] }>(smscs).then((r) => r.items);

export const createSMSC = (s: SMSCParams) =>
  apiFetch<SMSC>(smscs, { method: "POST", body: s });

export const updateSMSC = (s: SMSCParams) =>
  apiFetch<SMSC>(path(s.name), { method: "PUT", body: s });

export const deleteSMSC = (name: string) =>
  apiFetch<{ message: string }>(path(name), { method: "DELETE" });
