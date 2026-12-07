import "server-only";

import { cookies, headers } from "next/headers";

import type { StorePlacement } from "@/lib/store-highlight-placements";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8081").replace(/\/$/, "");


export interface AdminStoreHighlight {
  public_id: string;
  legacy_id: number;
  placement: StorePlacement;
  category_id: string;
  category_title: string;
  category_slug: string;
  image: string;
  display_order: number;
  version: number;
  created_at: string;
  updated_at: string;
}

export interface StoreHighlightCategoryOption {
  public_id: string;
  legacy_id: number;
  title: string;
  slug: string;
  enabled: boolean;
  parent_id?: string;
  highlighted: boolean;
}

export interface StoreHighlightAdministrationPage {
  placement: StorePlacement;
  highlights: AdminStoreHighlight[];
  categories: StoreHighlightCategoryOption[];
  pagination: { current_page: number; last_page: number; per_page: number; total: number };
}

interface Envelope<T> { success?: boolean; data?: T; meta?: { pagination?: StoreHighlightAdministrationPage["pagination"] }; error?: { message?: string } }

export class StoreHighlightAdministrationError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}


export async function getStoreHighlightAdministration(placement: StorePlacement, search: string, page: number): Promise<StoreHighlightAdministrationPage> {
  const cookieStore = await cookies(); const requestHeaders = await headers();
  const commonHeaders = { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" };
  const query = new URLSearchParams({ search, page: String(page), per_page: "12", locale: "fr" });
  const base = `${apiBaseURL}/api/v3/admin/store-highlights/${placement}`;
  const [listResponse, optionsResponse] = await Promise.all([
    fetch(`${base}?${query}`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
    fetch(`${base}/category-options?locale=fr`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
  ]);
  const [listPayload, optionsPayload] = await Promise.all([
    listResponse.json() as Promise<Envelope<AdminStoreHighlight[]>>,
    optionsResponse.json() as Promise<Envelope<StoreHighlightCategoryOption[]>>,
  ]);
  if (!listResponse.ok || !listPayload.success || !listPayload.data || !listPayload.meta?.pagination) {
    throw new StoreHighlightAdministrationError(listResponse.status, listPayload.error?.message ?? "L’administration des mises en avant est indisponible.");
  }
  if (!optionsResponse.ok || !optionsPayload.success || !optionsPayload.data) {
    throw new StoreHighlightAdministrationError(optionsResponse.status, optionsPayload.error?.message ?? "Les catégories boutique sont indisponibles.");
  }
  return { placement, highlights: listPayload.data, categories: optionsPayload.data, pagination: listPayload.meta.pagination };
}
