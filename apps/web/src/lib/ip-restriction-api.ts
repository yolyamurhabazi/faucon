import { cookies } from "next/headers";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8081").replace(/\/$/, "");

export type IPRestrictionType = "full_ip" | "ip_range" | "country";
export interface IPRestriction { public_id: string; type: IPRestrictionType; value: string; reason: string; active: boolean; version: number; created_at: string; updated_at: string }
export interface IPRestrictionFilters { search: string; type: string; status: string; page: number }
export interface IPRestrictionPage { restrictions: IPRestriction[]; pagination: { current_page: number; last_page: number; per_page: number; total: number }; country_enforcement: boolean; client_ip: string; client_country: string }
interface Envelope<T> { success?: boolean; data?: T; meta?: { pagination?: IPRestrictionPage["pagination"]; country_enforcement?: boolean; client_ip?: string; client_country?: string }; error?: { message?: string } }

export class IPRestrictionError extends Error { constructor(public readonly status: number, message: string) { super(message); } }

export async function getAdminIPRestrictions(filters: IPRestrictionFilters): Promise<IPRestrictionPage> {
  const cookieStore = await cookies();
  const query = new URLSearchParams({ search: filters.search, type: filters.type, status: filters.status, page: String(filters.page), per_page: "12" });
  const response = await fetch(`${apiBaseURL}/api/v3/admin/ip-restrictions?${query}`, { headers: { Accept: "application/json", Cookie: cookieStore.toString() }, cache: "no-store", signal: AbortSignal.timeout(10_000) });
  const payload = await response.json() as Envelope<IPRestriction[]>;
  if (!response.ok || !payload.success || !payload.data || !payload.meta?.pagination) throw new IPRestrictionError(response.status, payload.error?.message ?? "Les restrictions d’accès sont indisponibles.");
  return { restrictions: payload.data, pagination: payload.meta.pagination, country_enforcement: Boolean(payload.meta.country_enforcement), client_ip: payload.meta.client_ip ?? "", client_country: payload.meta.client_country ?? "" };
}
