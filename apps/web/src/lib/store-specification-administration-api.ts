import "server-only";

import { cookies, headers } from "next/headers";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8081").replace(/\/$/, "");

export type SpecificationInputType = "textarea" | "multi_value";

export interface AdminStoreSpecificationMultiValue {
  public_id: string;
  legacy_id: number;
  display_order: number;
  title: string;
  usage_count: number;
}

export interface AdminStoreSpecificationCategoryRef {
  public_id: string;
  legacy_id: number;
  title: string;
  slug: string;
}

export interface AdminStoreSpecification {
  public_id: string;
  legacy_id: number;
  input_type: SpecificationInputType;
  locale: string;
  title: string;
  version: number;
  category_count: number;
  multi_value_count: number;
  usage_count: number;
  categories: AdminStoreSpecificationCategoryRef[];
  multi_values: AdminStoreSpecificationMultiValue[];
  created_at: string;
  updated_at: string;
}

export interface StoreSpecificationCategoryOption {
  public_id: string;
  legacy_id: number;
  parent_id?: string;
  title: string;
  slug: string;
  enabled: boolean;
}

export interface StoreSpecificationAdministrationPage {
  specifications: AdminStoreSpecification[];
  categories: StoreSpecificationCategoryOption[];
  pagination: { current_page: number; last_page: number; per_page: number; total: number };
}

interface Envelope<T> { success?: boolean; data?: T; meta?: { pagination?: StoreSpecificationAdministrationPage["pagination"] }; error?: { message?: string } }

export class StoreSpecificationAdministrationError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

export async function getStoreSpecificationAdministration(search: string, category: string, inputType: string, page: number): Promise<StoreSpecificationAdministrationPage> {
  const cookieStore = await cookies(); const requestHeaders = await headers();
  const commonHeaders = { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" };
  const query = new URLSearchParams({ search, page: String(page), per_page: "12", locale: "fr" });
  if (category) query.set("category", category);
  if (inputType) query.set("input_type", inputType);
  const [listResponse, optionsResponse] = await Promise.all([
    fetch(`${apiBaseURL}/api/v3/admin/store-specifications?${query}`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
    fetch(`${apiBaseURL}/api/v3/admin/store-specifications/category-options?locale=fr`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
  ]);
  const [listPayload, optionsPayload] = await Promise.all([
    listResponse.json() as Promise<Envelope<AdminStoreSpecification[]>>,
    optionsResponse.json() as Promise<Envelope<StoreSpecificationCategoryOption[]>>,
  ]);
  if (!listResponse.ok || !listPayload.success || !listPayload.data || !listPayload.meta?.pagination) {
    throw new StoreSpecificationAdministrationError(listResponse.status, listPayload.error?.message ?? "L’administration des spécifications est indisponible.");
  }
  if (!optionsResponse.ok || !optionsPayload.success || !optionsPayload.data) {
    throw new StoreSpecificationAdministrationError(optionsResponse.status, optionsPayload.error?.message ?? "Les catégories boutique sont indisponibles.");
  }
  return { specifications: listPayload.data, categories: optionsPayload.data, pagination: listPayload.meta.pagination };
}
