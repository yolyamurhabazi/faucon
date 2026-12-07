import "server-only";

import { cookies, headers } from "next/headers";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8081").replace(/\/$/, "");

export interface AdminTrendingCategory {
  public_id: string;
  legacy_id: number;
  category_id: string;
  category_title: string;
  category_slug: string;
  icon: string;
  color: string;
  version: number;
  created_at: string;
  updated_at: string;
}
export interface TrendingCategoryOption { public_id: string; legacy_id: number; title: string; slug: string; enabled: boolean }
export interface TrendingCategoryAdministrationPage {
  trends: AdminTrendingCategory[];
  categories: TrendingCategoryOption[];
  pagination: { current_page: number; last_page: number; per_page: number; total: number };
}
interface Envelope<T> { success?: boolean; data?: T; meta?: { pagination?: TrendingCategoryAdministrationPage["pagination"] }; error?: { message?: string } }
export class TrendingCategoryAdministrationError extends Error { constructor(public readonly status: number, message: string) { super(message); } }

export async function getTrendingCategoryAdministration(search: string, page: number): Promise<TrendingCategoryAdministrationPage> {
  const cookieStore = await cookies(); const requestHeaders = await headers();
  const commonHeaders = { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" };
  const query = new URLSearchParams({ search, page: String(page), per_page: "12", locale: "fr" });
  const [trendsResponse, categoriesResponse] = await Promise.all([
    fetch(`${apiBaseURL}/api/v3/admin/trending-categories?${query}`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
    fetch(`${apiBaseURL}/api/v3/admin/trending-categories/category-options?locale=fr`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
  ]);
  const [trendsPayload, categoriesPayload] = await Promise.all([
    trendsResponse.json() as Promise<Envelope<AdminTrendingCategory[]>>,
    categoriesResponse.json() as Promise<Envelope<TrendingCategoryOption[]>>,
  ]);
  if (!trendsResponse.ok || !trendsPayload.success || !trendsPayload.data || !trendsPayload.meta?.pagination) throw new TrendingCategoryAdministrationError(trendsResponse.status, trendsPayload.error?.message ?? "L’administration des catégories tendances est indisponible.");
  if (!categoriesResponse.ok || !categoriesPayload.success || !categoriesPayload.data) throw new TrendingCategoryAdministrationError(categoriesResponse.status, categoriesPayload.error?.message ?? "Les catégories pédagogiques sont indisponibles.");
  return { trends: trendsPayload.data, categories: categoriesPayload.data, pagination: trendsPayload.meta.pagination };
}
