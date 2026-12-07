import "server-only";

import { cookies, headers } from "next/headers";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8081").replace(/\/$/, "");

export interface AdminStoreSeller {
  public_id: string;
  legacy_id?: number;
  display_name: string;
  status: string;
  banned: boolean;
  roles: string[];
  groups: string[];
  products_total: number;
  virtual_products: number;
  physical_products: number;
  published_products: number;
  pending_deliveries: number;
  currency?: string;
  net_sales_minor: number;
  virtual_sales_minor: number;
  physical_sales_minor: number;
  refunded_sales_minor: number;
  sales_count: number;
  last_sale_at?: string;
  first_product_at?: string;
}

export interface StoreSellerSummary {
  sellers: number;
  products: number;
  pending_deliveries: number;
  net_sales_minor: number;
  refunded_sales_minor: number;
}

export interface StoreSellerFilterOption {
  public_id?: string;
  code: string;
  label: string;
  sellers: number;
}

export interface StoreSellerAdministrationPage {
  sellers: AdminStoreSeller[];
  summary: StoreSellerSummary;
  pagination: { current_page: number; last_page: number; per_page: number; total: number };
  roles: StoreSellerFilterOption[];
  groups: StoreSellerFilterOption[];
}

export interface StoreSellerFilters {
  search: string;
  role: string;
  group: string;
}

interface Envelope<T> {
  success?: boolean;
  data?: T;
  meta?: { pagination?: StoreSellerAdministrationPage["pagination"]; summary?: StoreSellerSummary };
  error?: { message?: string };
}

export class StoreSellerAdministrationError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

export async function getStoreSellerAdministration(filters: StoreSellerFilters, page: number): Promise<StoreSellerAdministrationPage> {
  const cookieStore = await cookies(); const requestHeaders = await headers();
  const commonHeaders = { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" };
  const query = new URLSearchParams({ search: filters.search, page: String(page), per_page: "12" });
  if (filters.role) query.set("role", filters.role);
  if (filters.group) query.set("group", filters.group);
  const [listing, options] = await Promise.all([
    fetch(`${apiBaseURL}/api/v3/admin/store-sellers?${query}`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
    fetch(`${apiBaseURL}/api/v3/admin/store-sellers/filter-options`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
  ]);
  const payload = await listing.json() as Envelope<AdminStoreSeller[]>;
  if (!listing.ok || !payload.success || !payload.data || !payload.meta?.pagination || !payload.meta.summary) {
    throw new StoreSellerAdministrationError(listing.status, payload.error?.message ?? "L’administration des vendeurs est indisponible.");
  }
  const filterPayload = await options.json() as Envelope<{ roles: StoreSellerFilterOption[]; groups: StoreSellerFilterOption[] }>;
  if (!options.ok || !filterPayload.success || !filterPayload.data) {
    throw new StoreSellerAdministrationError(options.status, filterPayload.error?.message ?? "Les filtres des vendeurs sont indisponibles.");
  }
  return {
    sellers: payload.data,
    summary: payload.meta.summary,
    pagination: payload.meta.pagination,
    roles: filterPayload.data.roles,
    groups: filterPayload.data.groups,
  };
}
