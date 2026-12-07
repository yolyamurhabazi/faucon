import { cookies, headers } from "next/headers";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8080").replace(/\/$/, "");

export interface AdminAccount {
  public_id: string;
  legacy_id?: number;
  display_name: string;
  username?: string;
  email?: string;
  mobile?: string;
  avatar_path?: string;
  headline?: string;
  status: "active" | "pending" | "inactive";
  roles: string[];
  role_ids: string[];
  primary_role_id: string;
  contact_verified: boolean;
  access_content: boolean;
  banned: boolean;
  banned_from?: string;
  banned_until?: string;
  login_count: number;
  version: number;
  locale?: string;
  timezone?: string;
  currency?: string;
  group_id?: string;
  group_name?: string;
  active_sessions: number;
  created_at: string;
  updated_at: string;
  last_seen_at?: string;
}

export interface AdminAccountRoleOption {
  public_id: string;
  code: string;
  caption: string;
  is_system: boolean;
  is_administrator: boolean;
}

export interface AdminAccountGroupOption {
  public_id: string;
  name: string;
}

export interface AccountAdministrationFilters {
  search: string;
  status: string;
  role: string;
  verification: string;
  access: string;
  suspension: string;
  page: number;
}

export interface AccountAdministrationPage {
  accounts: AdminAccount[];
  roleOptions: AdminAccountRoleOption[];
  groupOptions: AdminAccountGroupOption[];
  canEdit: boolean;
  canCreate: boolean;
  pagination: { current_page: number; last_page: number; per_page: number; total: number };
}

interface Envelope<T> { success?: boolean; data?: T; meta?: { pagination?: AccountAdministrationPage["pagination"] }; error?: { message?: string } }

export class AccountAdministrationError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

export async function getAdminAccounts(filters: AccountAdministrationFilters, selectedID = ""): Promise<AccountAdministrationPage> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const query = new URLSearchParams({ search: filters.search, status: filters.status, role: filters.role, verification: filters.verification, access: filters.access, suspension: filters.suspension, page: String(filters.page), per_page: "20" });
  const common = { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" };
  const [response, roleResponse, editingResponse, provisioningResponse, selectedResponse] = await Promise.all([
    fetch(`${apiBaseURL}/api/v3/admin/accounts?${query}`, { headers: common, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
    fetch(`${apiBaseURL}/api/v3/admin/account-role-options`, { headers: common, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
    fetch(`${apiBaseURL}/api/v3/admin/account-editing-options`, { headers: common, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
    fetch(`${apiBaseURL}/api/v3/admin/account-provisioning-options`, { headers: common, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
    selectedID ? fetch(`${apiBaseURL}/api/v3/admin/accounts/${selectedID}`, { headers: common, cache: "no-store", signal: AbortSignal.timeout(10_000) }) : Promise.resolve(null),
  ]);
  const payload = await response.json() as Envelope<AdminAccount[]>;
  if (!response.ok || !payload.success || !payload.data || !payload.meta?.pagination) throw new AccountAdministrationError(response.status, payload.error?.message ?? "L’administration des comptes est indisponible.");
  const rolePayload = await roleResponse.json() as Envelope<AdminAccountRoleOption[]>;
  const editingPayload = await editingResponse.json() as Envelope<{ groups: AdminAccountGroupOption[] }>;
  const provisioningPayload = await provisioningResponse.json() as Envelope<{ roles: AdminAccountRoleOption[]; groups: AdminAccountGroupOption[] }>;
  const selectedPayload = selectedResponse ? await selectedResponse.json() as Envelope<AdminAccount> : null;
  const provisioning = provisioningResponse.ok && provisioningPayload.success && provisioningPayload.data ? provisioningPayload.data : null;
  const editing = editingResponse.ok && editingPayload.success && editingPayload.data ? editingPayload.data : null;
  const roleOptions = roleResponse.ok && rolePayload.success && rolePayload.data ? rolePayload.data : provisioning?.roles ?? [];
  const selected = selectedResponse?.ok && selectedPayload?.success && selectedPayload.data ? selectedPayload.data : null;
  const accounts = selected ? [selected, ...payload.data.filter((account) => account.public_id !== selected.public_id)] : payload.data;
  return { accounts, roleOptions, groupOptions: editing?.groups ?? provisioning?.groups ?? [], canEdit: Boolean(editing), canCreate: Boolean(provisioning), pagination: payload.meta.pagination };
}

export async function getAdminAccountByLegacyID(legacyID: string): Promise<AdminAccount> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const response = await fetch(`${apiBaseURL}/api/v3/admin/accounts/legacy/${legacyID}`, { headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" }, cache: "no-store", signal: AbortSignal.timeout(10_000) });
  const payload = await response.json() as Envelope<AdminAccount>;
  if (!response.ok || !payload.success || !payload.data) throw new AccountAdministrationError(response.status, payload.error?.message ?? "Compte introuvable.");
  return payload.data;
}
