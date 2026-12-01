import { apiFetch } from "@/queries/utils";

export interface Retention {
  max_age_days: number;
  max_calls: number;
}

export const MAX_RETENTION_DAYS = 3650;
export const MAX_RETENTION_CALLS = 1000000;

export const getRetention = () =>
  apiFetch<Retention>("/api/v1/settings/retention");

export const updateRetention = (r: Retention) =>
  apiFetch<Retention>("/api/v1/settings/retention", { method: "PUT", body: r });
