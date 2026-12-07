import { cookies, headers } from "next/headers";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8080").replace(/\/$/, "");

export interface AccountGroupMember { public_id: string; display_name: string; email?: string }
export interface AccountGroupCommission { source: string; type: "percent" | "fixed_amount"; value: string }
export interface AccountGroupQuotas {
  instructors_count: number | null; students_count: number | null; courses_capacity: number | null; courses_count: number | null;
  meeting_count: number | null; product_count: number | null; events_count: number | null; meeting_packages_count: number | null; jobs_count: number | null;
  status: "disabled" | "active";
}
export interface AdminAccountGroup {
  public_id: string; name: string; status: "active" | "inactive"; discount_percent: number | null; version: number; member_count: number;
  members: AccountGroupMember[]; commissions: AccountGroupCommission[]; quotas: AccountGroupQuotas; created_at: string; updated_at: string;
}
export interface AccountGroupFilters { search: string; status: string; page: number }
export interface AccountGroupAdministrationPage { groups: AdminAccountGroup[]; memberOptions: AccountGroupMember[]; pagination: { current_page: number; last_page: number; per_page: number; total: number } }
interface Envelope<T> { success?: boolean; data?: T; meta?: { pagination?: AccountGroupAdministrationPage["pagination"] }; error?: { message?: string } }

export class AccountGroupAdministrationError extends Error { constructor(public readonly status: number, message: string) { super(message); } }

export async function getAdminAccountGroups(filters: AccountGroupFilters): Promise<AccountGroupAdministrationPage> {
  const cookieStore = await cookies(), requestHeaders = await headers();
  const common = { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" };
  const query = new URLSearchParams({ search: filters.search, status: filters.status, page: String(filters.page), per_page: "12" });
  const [groupResponse, memberResponse] = await Promise.all([
    fetch(`${apiBaseURL}/api/v3/admin/account-groups?${query}`, { headers: common, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
    fetch(`${apiBaseURL}/api/v3/admin/account-groups/member-options`, { headers: common, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
  ]);
  const payload = await groupResponse.json() as Envelope<AdminAccountGroup[]>;
  if (!groupResponse.ok || !payload.success || !payload.data || !payload.meta?.pagination) throw new AccountGroupAdministrationError(groupResponse.status, payload.error?.message ?? "L’administration des groupes est indisponible.");
  const memberPayload = await memberResponse.json() as Envelope<AccountGroupMember[]>;
  return { groups: payload.data, memberOptions: memberResponse.ok && memberPayload.success && memberPayload.data ? memberPayload.data : [], pagination: payload.meta.pagination };
}
