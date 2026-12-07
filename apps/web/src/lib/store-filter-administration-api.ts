import "server-only";

import { cookies, headers } from "next/headers";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8081").replace(/\/$/, "");

export interface AdminStoreFilterOption {
  public_id: string;
  legacy_id: number;
  display_order: number;
  title: string;
  usage_count: number;
}

export interface AdminStoreFilter {
  public_id: string;
  legacy_id: number;
  category_id: string;
  category_title: string;
  category_slug: string;
  locale: string;
  title: string;
  version: number;
  option_count: number;
  usage_count: number;
  options: AdminStoreFilterOption[];
  created_at: string;
  updated_at: string;
}

export interface StoreFilterCategoryOption {
  public_id: string;
  legacy_id: number;
  title: string;
  slug: string;
  enabled: boolean;
}

export interface StoreFilterAdministrationPage {
  filters: AdminStoreFilter[];
  categories: StoreFilterCategoryOption[];
  pagination: { current_page: number; last_page: number; per_page: number; total: number };
}

interface Envelope<T> {
  success?: boolean;
  data?: T;
  meta?: { pagination?: StoreFilterAdministrationPage["pagination"] };
  error?: { message?: string };
}

export class StoreFilterAdministrationError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

export async function getStoreFilterAdministration(search: string, category: string, page: number): Promise<StoreFilterAdministrationPage> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const commonHeaders = { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" };
  const query = new URLSearchParams({ search, category, page: String(page), per_page: "12", locale: "fr" });
  const [filtersResponse, categoriesResponse] = await Promise.all([
    fetch(`${apiBaseURL}/api/v3/admin/store-filters?${query}`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
    fetch(`${apiBaseURL}/api/v3/admin/store-filters/category-options?locale=fr`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
  ]);
  const [filtersPayload, categoriesPayload] = await Promise.all([
    filtersResponse.json() as Promise<Envelope<AdminStoreFilter[]>>,
    categoriesResponse.json() as Promise<Envelope<StoreFilterCategoryOption[]>>,
  ]);
  if (!filtersResponse.ok || !filtersPayload.success || !filtersPayload.data || !filtersPayload.meta?.pagination) {
    throw new StoreFilterAdministrationError(filtersResponse.status, filtersPayload.error?.message ?? "L’administration des filtres boutique est indisponible.");
  }
  if (!categoriesResponse.ok || !categoriesPayload.success || !categoriesPayload.data) {
    throw new StoreFilterAdministrationError(categoriesResponse.status, categoriesPayload.error?.message ?? "Les catégories boutiques sont indisponibles.");
  }
  return { filters: filtersPayload.data, categories: categoriesPayload.data, pagination: filtersPayload.meta.pagination };
}
