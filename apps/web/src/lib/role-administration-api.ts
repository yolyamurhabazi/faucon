import { cookies, headers } from "next/headers";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8080").replace(/\/$/, "");

export interface AdminRole {
  public_id: string;
  code: string;
  caption: string;
  is_administrator: boolean;
  is_system: boolean;
  version: number;
  account_count: number;
  permission_count: number;
  permission_ids: string[];
  permission_codes: string[];
  created_at: string;
  updated_at: string;
}

export interface AdminPermission {
  public_id: string;
  parent_id?: string;
  code: string;
  caption: string;
  audience: "admin" | "panel";
}

export interface RoleAdministrationPage {
  roles: AdminRole[];
  permissions: AdminPermission[];
  pagination: { current_page: number; last_page: number; per_page: number; total: number };
}

interface Envelope<T> { success?: boolean; data?: T; meta?: { pagination?: RoleAdministrationPage["pagination"] }; error?: { message?: string } }

export class RoleAdministrationError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

export async function getRoleAdministration(search: string, page: number): Promise<RoleAdministrationPage> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const commonHeaders = { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" };
  const [rolesResponse, permissionsResponse] = await Promise.all([
    fetch(`${apiBaseURL}/api/v3/admin/roles?${new URLSearchParams({ search, page: String(page), per_page: "12", locale: "fr" })}`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
    fetch(`${apiBaseURL}/api/v3/admin/role-permissions`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
  ]);
  const [rolesPayload, permissionsPayload] = await Promise.all([
    rolesResponse.json() as Promise<Envelope<AdminRole[]>>,
    permissionsResponse.json() as Promise<Envelope<AdminPermission[]>>,
  ]);
  if (!rolesResponse.ok || !rolesPayload.success || !rolesPayload.data || !rolesPayload.meta?.pagination) throw new RoleAdministrationError(rolesResponse.status, rolesPayload.error?.message ?? "L’administration des rôles est indisponible.");
  if (!permissionsResponse.ok || !permissionsPayload.success || !permissionsPayload.data) throw new RoleAdministrationError(permissionsResponse.status, permissionsPayload.error?.message ?? "Le catalogue des permissions est indisponible.");
  return { roles: rolesPayload.data, permissions: permissionsPayload.data, pagination: rolesPayload.meta.pagination };
}
