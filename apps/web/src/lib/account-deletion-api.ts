import { cookies, headers } from "next/headers";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8080").replace(/\/$/, "");

export type AccountDeletionStatus = "pending" | "approved" | "rejected" | "canceled";

export interface AccountDeletionRequest {
  public_id: string;
  account_id: string;
  display_name: string;
  email?: string;
  status: AccountDeletionStatus;
  version: number;
  requested_at: string;
  reviewed_by?: string;
  reviewer_name?: string;
  reviewed_at?: string;
  decision_reason?: string;
  created_at: string;
  updated_at: string;
}

export interface AccountDeletionFilters { search: string; status: string; from: string; to: string; page: number }
export interface AccountDeletionPage { requests: AccountDeletionRequest[]; pagination: { current_page: number; last_page: number; per_page: number; total: number } }
interface Envelope<T> { success?: boolean; data?: T; meta?: { pagination?: AccountDeletionPage["pagination"] }; error?: { message?: string } }

export class AccountDeletionError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

export async function getMyAccountDeletionRequest(): Promise<AccountDeletionRequest | null> {
  const cookieStore = await cookies();
  const response = await fetch(`${apiBaseURL}/api/v3/me/account-deletion-request`, { headers: { Accept: "application/json", Cookie: cookieStore.toString() }, cache: "no-store", signal: AbortSignal.timeout(10_000) });
  const payload = await response.json() as Envelope<AccountDeletionRequest | null>;
  if (!response.ok || !payload.success) throw new AccountDeletionError(response.status, payload.error?.message ?? "La demande de suppression est indisponible.");
  return payload.data ?? null;
}

export async function getAdminAccountDeletionRequests(filters: AccountDeletionFilters): Promise<AccountDeletionPage> {
  const cookieStore = await cookies(), requestHeaders = await headers();
  const query = new URLSearchParams({ search: filters.search, status: filters.status, from: filters.from, to: filters.to, page: String(filters.page), per_page: "12" });
  const response = await fetch(`${apiBaseURL}/api/v3/admin/account-deletion-requests?${query}`, { headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" }, cache: "no-store", signal: AbortSignal.timeout(10_000) });
  const payload = await response.json() as Envelope<AccountDeletionRequest[]>;
  if (!response.ok || !payload.success || !payload.data || !payload.meta?.pagination) throw new AccountDeletionError(response.status, payload.error?.message ?? "Les demandes de suppression sont indisponibles.");
  return { requests: payload.data, pagination: payload.meta.pagination };
}
