import { apiFetch } from "@/queries/utils";

export interface Status {
  version: string;
  revision: string;
}

export interface Check {
  name: string;
  ok: boolean;
  detail: string;
}

export interface Readiness {
  ready: boolean;
  checks: Check[];
}

export const getStatus = () => apiFetch<Status>("/api/v1/status");

export async function getReadiness(): Promise<Readiness> {
  const response = await fetch("/api/v1/readyz");
  const data: { result: Readiness } = await response.json();
  return data.result;
}
