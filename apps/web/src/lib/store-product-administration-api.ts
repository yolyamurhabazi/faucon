import "server-only";

import { cookies, headers } from "next/headers";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8081").replace(/\/$/, "");

export interface ProductCommission {
  kind: "percent" | "fixed_amount";
  basis_points?: number | null;
  fixed_minor?: number | null;
}

export interface ProductTranslation {
  locale: string;
  title: string;
  summary?: string;
  description?: string;
  seo_description?: string;
}

export interface ProductMedia {
  public_id: string;
  kind: "thumbnail" | "image" | "video";
  path: string;
}

export interface ProductFileEntry {
  public_id: string;
  legacy_id: number;
  display_order: number;
  title?: string;
}

export interface ProductFaq {
  public_id: string;
  legacy_id: number;
  display_order: number;
  title: string;
  answer: string;
  version: number;
}

export interface ProductSelectedSpecification {
  public_id: string;
  specification_id: string;
  label?: string;
  input_type: string;
  display_order: number;
  value?: string;
  multi_values?: string[];
}

export interface AdminStoreProduct {
  public_id: string;
  legacy_id?: number | null;
  slug: string;
  product_type: "virtual" | "physical";
  status: "active" | "pending" | "draft" | "inactive";
  creator_id: string;
  creator_name?: string;
  creator_is_staff: boolean;
  category_id?: string;
  category_title?: string;
  title?: string;
  currency: string;
  price_minor: number;
  reward_points?: number;
  tax_basis_points?: number;
  commission: ProductCommission;
  delivery_fee_minor?: number;
  delivery_estimated_days?: number;
  ordering_enabled: boolean;
  unlimited_inventory: boolean;
  inventory?: number;
  inventory_warning?: number;
  sold_quantity: number;
  remaining_inventory?: number;
  sales_count: number;
  net_income_minor: number;
  rating: string;
  review_count: number;
  has_live_discount: boolean;
  message_for_reviewer?: string;
  moderation_note?: string;
  moderated_by?: string;
  submitted_at?: string;
  published_at?: string;
  inventory_updated_at?: string;
  version: number;
  created_at: string;
  updated_at: string;
  translations?: ProductTranslation[];
  media?: ProductMedia[];
  files?: ProductFileEntry[];
  faqs?: ProductFaq[];
  filter_option_ids?: string[];
  selected_specifications?: ProductSelectedSpecification[];
}

export interface StoreProductSummary {
  total: number;
  active: number;
  pending: number;
  draft: number;
  inactive: number;
  physical_products: number;
  virtual_products: number;
  physical_sales: number;
  virtual_sales: number;
  net_income_minor: number;
}

export interface StoreProductFormOptions {
  categories: { public_id: string; parent_id?: string; title: string; slug: string; enabled: boolean }[];
  creators: { public_id: string; name: string; is_staff: boolean }[];
  currency: string;
}

export interface StoreProductFilters {
  search: string;
  category: string;
  status: string;
  creator: string;
  sort: string;
  discounted: string;
}

export interface StoreProductAdministrationPage {
  products: AdminStoreProduct[];
  summary: StoreProductSummary;
  options: StoreProductFormOptions;
  detail: AdminStoreProduct | null;
  pagination: { current_page: number; last_page: number; per_page: number; total: number };
}

interface Envelope<T> {
  success?: boolean;
  data?: T;
  meta?: { pagination?: StoreProductAdministrationPage["pagination"]; summary?: StoreProductSummary };
  error?: { message?: string };
}

export class StoreProductAdministrationError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

export async function getStoreProductAdministration(
  filters: StoreProductFilters,
  page: number,
  inHouse: boolean,
  detailID: string,
): Promise<StoreProductAdministrationPage> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const commonHeaders = { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" };
  const query = new URLSearchParams({ search: filters.search, page: String(page), per_page: "10", locale: "fr" });
  for (const key of ["category", "status", "creator", "sort", "discounted"] as const) {
    if (filters[key]) query.set(key, filters[key]);
  }
  const listingPath = inHouse ? "/api/v3/admin/store-products/in-house" : "/api/v3/admin/store-products";
  const requests: Promise<Response>[] = [
    fetch(`${apiBaseURL}${listingPath}?${query}`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(15_000) }),
    fetch(`${apiBaseURL}/api/v3/admin/store-products/form-options?locale=fr`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(15_000) }),
  ];
  if (detailID) {
    requests.push(fetch(`${apiBaseURL}/api/v3/admin/store-products/${detailID}?locale=fr`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(15_000) }));
  }
  const [listing, optionsResponse, detailResponse] = await Promise.all(requests);
  const payload = await listing.json() as Envelope<AdminStoreProduct[]>;
  if (!listing.ok || !payload.success || !payload.data || !payload.meta?.pagination || !payload.meta.summary) {
    throw new StoreProductAdministrationError(listing.status, payload.error?.message ?? "L’administration des produits est indisponible.");
  }
  // Les options du formulaire exigent la permission de création : un
  // administrateur qui ne peut que lire garde la liste, sans le formulaire.
  let options: StoreProductFormOptions = { categories: [], creators: [], currency: "EUR" };
  if (optionsResponse.ok) {
    const optionPayload = await optionsResponse.json() as Envelope<StoreProductFormOptions>;
    if (optionPayload.success && optionPayload.data) options = optionPayload.data;
  }
  let detail: AdminStoreProduct | null = null;
  if (detailResponse?.ok) {
    const detailPayload = await detailResponse.json() as Envelope<AdminStoreProduct>;
    if (detailPayload.success && detailPayload.data) detail = detailPayload.data;
  }
  return { products: payload.data, summary: payload.meta.summary, options, detail, pagination: payload.meta.pagination };
}
