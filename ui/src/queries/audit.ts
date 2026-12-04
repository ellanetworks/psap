import { apiFetch, withQuery, type Page } from "@/queries/utils";

export interface AuditLog {
  id: number;
  timestamp: string;
  user: string;
  action: string;
  ip: string;
  details: string;
}

export interface AuditQuery {
  page: number;
  perPage: number;
  user?: string;
  action?: string;
  start?: string;
  end?: string;
}

export const listAuditLogs = ({ page, perPage, ...filters }: AuditQuery) =>
  apiFetch<Page<AuditLog>>(
    withQuery("/api/v1/logs/audit", {
      page,
      per_page: perPage,
      ...filters,
    }),
  );

export const listAuditFilters = () =>
  apiFetch<{ users: string[]; actions: string[] }>(
    "/api/v1/logs/audit/filters",
  );

export const getAuditRetention = () =>
  apiFetch<{ days: number }>("/api/v1/logs/audit/retention");

export const updateAuditRetention = (days: number) =>
  apiFetch<{ days: number }>("/api/v1/logs/audit/retention", {
    method: "PUT",
    body: { days },
  });
