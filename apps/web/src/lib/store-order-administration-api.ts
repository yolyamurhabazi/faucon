import "server-only";

import { cookies, headers } from "next/headers";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8081").replace(/\/$/, "");

export interface AdminStoreOrderLine {
  sale_id: string;
  order_id: string;
  order_reference: string;
  order_item_id?: string;
  fulfillment_id?: string;
  product_id: string;
  product_slug: string;
  product_title?: string;
  product_type: string;
  seller_id: string;
  seller_name?: string;
  seller_is_staff: boolean;
  buyer_id: string;
  buyer_name?: string;
  currency: string;
  quantity: number;
  amount_minor: number;
  discount_minor: number;
  tax_minor: number;
  shipping_minor: number;
  commission_minor: number;
  total_minor: number;
  seller_net_minor: number;
  sale_status: "active" | "refunded";
  fulfillment_kind?: string;
  fulfillment_status?: string;
  tracking_code?: string;
  restocked: boolean;
  buyer_message?: string;
  payment_method: string;
  sold_at: string;
  refunded_at?: string;
  tracking_code_set_at?: string;
  order_refunded_minor: number;
  order_total_minor: number;
}

export interface StoreOrderSummary {
  lines: number;
  active: number;
  refunded: number;
  pending_delivery: number;
  shipped: number;
  delivered: number;
  gross_minor: number;
  refunded_minor: number;
  seller_net_minor: number;
  commission_minor: number;
}

export interface StoreOrderFilters {
  search: string;
  status: string;
  delivery: string;
  seller: string;
  sort: string;
  from: string;
  to: string;
}

export interface StoreOrderAdministrationPage {
  lines: AdminStoreOrderLine[];
  summary: StoreOrderSummary;
  pagination: { current_page: number; last_page: number; per_page: number; total: number };
}

interface Envelope<T> {
  success?: boolean;
  data?: T;
  meta?: { pagination?: StoreOrderAdministrationPage["pagination"]; summary?: StoreOrderSummary };
  error?: { message?: string };
}

export class StoreOrderAdministrationError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

export async function getStoreOrderAdministration(
  filters: StoreOrderFilters,
  page: number,
  inHouse: boolean,
): Promise<StoreOrderAdministrationPage> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const commonHeaders = { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" };
  const query = new URLSearchParams({ search: filters.search, page: String(page), per_page: "10" });
  for (const key of ["status", "delivery", "seller", "sort", "from", "to"] as const) {
    if (filters[key]) query.set(key, filters[key]);
  }
  const path = inHouse ? "/api/v3/admin/store-orders/in-house" : "/api/v3/admin/store-orders";
  const response = await fetch(`${apiBaseURL}${path}?${query}`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(15_000) });
  const payload = await response.json() as Envelope<AdminStoreOrderLine[]>;
  if (!response.ok || !payload.success || !payload.data || !payload.meta?.pagination || !payload.meta.summary) {
    throw new StoreOrderAdministrationError(response.status, payload.error?.message ?? "L’administration des commandes est indisponible.");
  }
  return { lines: payload.data, summary: payload.meta.summary, pagination: payload.meta.pagination };
}
