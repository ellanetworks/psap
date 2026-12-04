import {
  apiFetch,
  withQuery,
  type Page,
  type PageParams,
} from "@/queries/utils";

export enum RoleID {
  Admin = 1,
  CallTaker = 2,
  DispatchSystem = 3,
}

export const hasAPITokens = (role: RoleID) =>
  role === RoleID.Admin || role === RoleID.DispatchSystem;

export const roleLabels: Record<RoleID, string> = {
  [RoleID.Admin]: "Admin",
  [RoleID.CallTaker]: "Call Taker",
  [RoleID.DispatchSystem]: "Dispatch System",
};

export const roleDescriptions: Record<RoleID, string> = {
  [RoleID.Admin]: "Everything, including connections and users.",
  [RoleID.CallTaker]: "Reads and replies to texts, and sees location.",
  [RoleID.DispatchSystem]:
    "Reads incidents through the API, with an API token. Cannot log in.",
};

export interface User {
  email: string;
  role_id: RoleID;
  password_set: boolean;
  oidc_linked: boolean;
  available: boolean;
}

export const MIN_PASSWORD_LENGTH = 8;
export const MAX_PASSWORD_LENGTH = 72;

export const passwordError = (password: string): string | undefined => {
  const bytes = new TextEncoder().encode(password).length;
  if (bytes < MIN_PASSWORD_LENGTH) {
    return `At least ${MIN_PASSWORD_LENGTH} characters.`;
  }
  if (bytes > MAX_PASSWORD_LENGTH) {
    return `At most ${MAX_PASSWORD_LENGTH} bytes.`;
  }
  return undefined;
};

const userPath = (email: string) =>
  `/api/v1/users/${encodeURIComponent(email)}`;

export const getMyUser = () => apiFetch<User>("/api/v1/users/me");

export const updateMyAvailability = (available: boolean) =>
  apiFetch<User>("/api/v1/users/me/availability", {
    method: "PUT",
    body: { available },
  });

export const updateUserAvailability = (email: string, available: boolean) =>
  apiFetch<User>(`/api/v1/users/${encodeURIComponent(email)}/availability`, {
    method: "PUT",
    body: { available },
  });

export const updateMyPassword = (currentPassword: string, password: string) =>
  apiFetch<void>("/api/v1/users/me/password", {
    method: "PUT",
    body: { current_password: currentPassword, password },
  });

export const listUsers = ({ page = 1, perPage = 25 }: PageParams = {}) =>
  apiFetch<Page<User>>(withQuery("/api/v1/users", { page, per_page: perPage }));

export const getUser = (email: string) => apiFetch<User>(userPath(email));

export const createUser = (email: string, password: string, roleId: RoleID) =>
  apiFetch<void>("/api/v1/users", {
    method: "POST",
    body: { email, password, role_id: roleId },
  });

export const updateUserRole = (email: string, roleId: RoleID) =>
  apiFetch<void>(userPath(email), {
    method: "PUT",
    body: { role_id: roleId },
  });

export const removeUserPassword = (email: string) =>
  apiFetch<void>(`${userPath(email)}/password`, { method: "DELETE" });

export const unlinkUser = (email: string) =>
  apiFetch<void>(`${userPath(email)}/oidc`, { method: "DELETE" });

export const updateUserPassword = (email: string, password: string) =>
  apiFetch<void>(`${userPath(email)}/password`, {
    method: "PUT",
    body: { password },
  });

export const deleteUser = (email: string) =>
  apiFetch<void>(userPath(email), { method: "DELETE" });
