import "server-only";

import { cookies, headers } from "next/headers";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8081").replace(/\/$/, "");

export interface AdminStoreCategory {
  public_id: string;
  legacy_id: number;
  parent_id?: string;
  parent_title?: string;
  slug: string;
  enabled: boolean;
  display_order: number;
  icon?: string;
  locale: string;
  title: string;
  subtitle?: string;
  seo_title?: string;
  seo_description?: string;
  version: number;
  child_count: number;
  product_count: number;
  created_at: string;
  updated_at: string;
}

export interface StoreCategoryAdministrationPage {
  categories: AdminStoreCategory[];
  parents: AdminStoreCategory[];
  pagination: { current_page: number; last_page: number; per_page: number; total: number };
}

interface Envelope<T> { success?: boolean; data?: T; meta?: { pagination?: StoreCategoryAdministrationPage["pagination"] }; error?: { message?: string } }

export class StoreCategoryAdministrationError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

export async function getStoreCategoryAdministration(search: string, page: number): Promise<StoreCategoryAdministrationPage> {
  const cookieStore = await cookies(); const requestHeaders = await headers();
  const commonHeaders = { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" };
  const query = new URLSearchParams({ search, page: String(page), per_page: "12", locale: "fr" });
  const [listResponse, parentsResponse] = await Promise.all([
    fetch(`${apiBaseURL}/api/v3/admin/store-categories?${query}`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
    fetch(`${apiBaseURL}/api/v3/admin/store-categories/parent-options?locale=fr`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
  ]);
  const [listPayload, parentsPayload] = await Promise.all([
    listResponse.json() as Promise<Envelope<AdminStoreCategory[]>>,
    parentsResponse.json() as Promise<Envelope<AdminStoreCategory[]>>,
  ]);
  if (!listResponse.ok || !listPayload.success || !listPayload.data || !listPayload.meta?.pagination) {
    throw new StoreCategoryAdministrationError(listResponse.status, listPayload.error?.message ?? "L’administration des catégories boutique est indisponible.");
  }
  if (!parentsResponse.ok || !parentsPayload.success || !parentsPayload.data) {
    throw new StoreCategoryAdministrationError(parentsResponse.status, parentsPayload.error?.message ?? "Les catégories racines sont indisponibles.");
  }
  return { categories: listPayload.data, parents: parentsPayload.data, pagination: listPayload.meta.pagination };
}
