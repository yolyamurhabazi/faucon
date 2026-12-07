import { cookies, headers } from "next/headers";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8080").replace(/\/$/, "");

export interface AdminLoginSession {
  public_id: string;
  source: "native" | "legacy";
  account_id: string;
  display_name: string;
  email?: string;
  status: "active" | "revoked" | "expired" | "archived";
  browser?: string;
  device?: string;
  operating_system?: string;
  location?: string;
  started_at: string;
  last_seen_at?: string;
  ended_at?: string;
  expires_at?: string;
  end_reason?: string;
  can_revoke: boolean;
}

export interface LoginSessionFilters { search: string; source: string; status: string; from: string; to: string; page: number }
export interface LoginSessionPage { sessions: AdminLoginSession[]; pagination: { current_page: number; last_page: number; per_page: number; total: number } }
interface Envelope<T> { success?: boolean; data?: T; meta?: { pagination?: LoginSessionPage["pagination"] }; error?: { message?: string } }
export class SessionAdministrationError extends Error { constructor(public readonly status: number, message: string) { super(message); } }

export async function getAdminLoginSessions(filters: LoginSessionFilters): Promise<LoginSessionPage> {
  const cookieStore = await cookies(), requestHeaders = await headers();
  const query = new URLSearchParams({ search: filters.search, source: filters.source, status: filters.status, from: filters.from, to: filters.to, page: String(filters.page), per_page: "20" });
  const response = await fetch(`${apiBaseURL}/api/v3/admin/login-sessions?${query}`, { headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" }, cache: "no-store", signal: AbortSignal.timeout(10_000) });
  const payload = await response.json() as Envelope<AdminLoginSession[]>;
  if (!response.ok || !payload.success || !payload.data || !payload.meta?.pagination) throw new SessionAdministrationError(response.status, payload.error?.message ?? "L’historique des connexions est indisponible.");
  return { sessions: payload.data, pagination: payload.meta.pagination };
}
