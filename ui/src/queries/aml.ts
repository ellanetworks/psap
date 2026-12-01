import { apiFetch } from "@/queries/utils";

export interface AMLReport {
  id: number;
  latitude: number | null;
  longitude: number | null;
  radius: number | null;
  time_of_positioning: string | null;
  confidence: number | null;
  method: string;
}

export const METHOD_LABELS: Record<string, string> = {
  G: "GNSS",
  W: "Wi-Fi",
  C: "Cell",
  N: "None",
};

export const located = (r: AMLReport) =>
  ["G", "W", "C"].includes(r.method) &&
  r.latitude !== null &&
  r.longitude !== null &&
  (r.latitude !== 0 || r.longitude !== 0);

export const listAMLReports = (msisdn: string) =>
  apiFetch<{ items: AMLReport[] }>(
    `/api/v1/aml?order=desc&limit=50&msisdn=${encodeURIComponent(msisdn)}`,
  ).then((r) => r.items.reverse());
