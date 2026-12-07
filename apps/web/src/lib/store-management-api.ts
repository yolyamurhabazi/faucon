import "server-only";

import { cookies, headers } from "next/headers";
import type { StorePagination, StoreProduct } from "@/lib/store-api";

export interface ManagedStoreProduct extends StoreProduct {
  status: "draft" | "pending" | "active" | "inactive";
  ordering_enabled: boolean;
  inventory?: number;
  inventory_warning?: number;
  submitted_at?: string;
  published_at?: string;
  moderation_note?: string;
}

interface Envelope<T> { success: boolean; data?: T; error?: { message?: string }; meta?: { pagination?: StorePagination } }
export class StoreManagementError extends Error { constructor(public readonly status: number, message: string) { super(message); } }
const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function getOwnedProducts(filters: { status: string; search: string; page: number }) {
  return requestManaged("/api/v3/me/products", filters);
}
export async function getProductModerationQueue(filters: { search: string; page: number }) {
  return requestManaged("/api/v3/admin/products/moderation", { status: "", ...filters });
}

async function requestManaged(path: string, filters: { status: string; search: string; page: number }) {
  const cookieStore = await cookies(), requestHeaders = await headers();
  const query = new URLSearchParams({ status: filters.status, search: filters.search, page: String(filters.page), per_page: "12", locale: "fr" });
  const response = await fetch(`${apiBaseURL}${path}?${query}`, { headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" }, cache: "no-store", signal: AbortSignal.timeout(10_000) });
  const payload = await response.json() as Envelope<ManagedStoreProduct[]>;
  if (!response.ok || !payload.success) throw new StoreManagementError(response.status, payload.error?.message ?? "Product management unavailable");
  return { items: payload.data ?? [], pagination: payload.meta?.pagination ?? { current_page: 1, last_page: 1, per_page: 12, total: 0 } };
}
