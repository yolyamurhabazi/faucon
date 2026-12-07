import "server-only";

import { cookies, headers } from "next/headers";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8081").replace(/\/$/, "");

export interface AdminStoreDiscount {
  public_id: string;
  legacy_id: number;
  product_id: string;
  product_slug: string;
  product_title?: string;
  seller_name?: string;
  currency: string;
  price_minor: number;
  discounted_price_minor: number;
  name?: string;
  percent: number;
  usage_cap?: number;
  usage_count: number;
  remaining_uses?: number;
  status: "active" | "inactive";
  starts_at: string;
  ends_at: string;
  live: boolean;
  version: number;
  created_at: string;
  updated_at: string;
}

export interface StoreDiscountSummary {
  total: number;
  live: number;
  scheduled: number;
  expired: number;
  inactive: number;
  discounted_products: number;
}

export interface StoreDiscountProductOption {
  public_id: string;
  legacy_id?: number;
  slug: string;
  title?: string;
  currency: string;
  price_minor: number;
  status: string;
  active_discount: boolean;
}

export interface StoreDiscountFilters {
  search: string;
  status: string;
  product: string;
  sort: string;
  from: string;
  to: string;
}

export interface StoreDiscountAdministrationPage {
  discounts: AdminStoreDiscount[];
  summary: StoreDiscountSummary;
  products: StoreDiscountProductOption[];
  pagination: { current_page: number; last_page: number; per_page: number; total: number };
}

interface Envelope<T> {
  success?: boolean;
  data?: T;
  meta?: { pagination?: StoreDiscountAdministrationPage["pagination"]; summary?: StoreDiscountSummary };
  error?: { message?: string };
}

export class StoreDiscountAdministrationError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

export async function getStoreDiscountAdministration(filters: StoreDiscountFilters, page: number): Promise<StoreDiscountAdministrationPage> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const commonHeaders = { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" };
  const query = new URLSearchParams({ search: filters.search, page: String(page), per_page: "10" });
  for (const key of ["status", "product", "sort", "from", "to"] as const) {
    if (filters[key]) query.set(key, filters[key]);
  }
  const [listing, options] = await Promise.all([
    fetch(`${apiBaseURL}/api/v3/admin/store-discounts?${query}`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
    fetch(`${apiBaseURL}/api/v3/admin/store-discounts/product-options`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
  ]);
  const payload = await listing.json() as Envelope<AdminStoreDiscount[]>;
  if (!listing.ok || !payload.success || !payload.data || !payload.meta?.pagination || !payload.meta.summary) {
    throw new StoreDiscountAdministrationError(listing.status, payload.error?.message ?? "L’administration des remises est indisponible.");
  }
  // La liste de produits exige la permission de création : un administrateur
  // qui ne peut que lire garde l'écran, sans le formulaire.
  let products: StoreDiscountProductOption[] = [];
  if (options.ok) {
    const optionPayload = await options.json() as Envelope<StoreDiscountProductOption[]>;
    if (optionPayload.success && optionPayload.data) products = optionPayload.data;
  }
  return { discounts: payload.data, summary: payload.meta.summary, products, pagination: payload.meta.pagination };
}
