import "server-only";

import { cookies, headers } from "next/headers";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8081").replace(/\/$/, "");

export type ReviewStatus = "pending" | "active";

export interface AdminStoreReview {
  public_id: string;
  legacy_id: number;
  product_id: string;
  product_slug: string;
  product_title?: string;
  author_id: string;
  author_name?: string;
  product_quality: number;
  purchase_worth: number;
  delivery_quality: number;
  seller_quality: number;
  rating: number;
  body?: string;
  status: ReviewStatus;
  version: number;
  moderator_name?: string;
  moderated_at?: string;
  created_at: string;
  updated_at: string;
}

export interface StoreReviewSummary {
  total: number;
  published: number;
  pending: number;
  average_rating: number;
  products_without_review: number;
}

export interface StoreReviewAdministrationPage {
  reviews: AdminStoreReview[];
  summary: StoreReviewSummary;
  pagination: { current_page: number; last_page: number; per_page: number; total: number };
}

interface Envelope<T> {
  success?: boolean;
  data?: T;
  meta?: { pagination?: StoreReviewAdministrationPage["pagination"]; summary?: StoreReviewSummary };
  error?: { message?: string };
}

export class StoreReviewAdministrationError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

export interface StoreReviewFilters {
  search: string;
  status: string;
  product: string;
  from: string;
  to: string;
}

export async function getStoreReviewAdministration(filters: StoreReviewFilters, page: number): Promise<StoreReviewAdministrationPage> {
  const cookieStore = await cookies(); const requestHeaders = await headers();
  const commonHeaders = { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" };
  const query = new URLSearchParams({ search: filters.search, page: String(page), per_page: "12" });
  for (const key of ["status", "product", "from", "to"] as const) {
    if (filters[key]) query.set(key, filters[key]);
  }
  const response = await fetch(`${apiBaseURL}/api/v3/admin/store-reviews?${query}`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(10_000) });
  const payload = await response.json() as Envelope<AdminStoreReview[]>;
  if (!response.ok || !payload.success || !payload.data || !payload.meta?.pagination || !payload.meta.summary) {
    throw new StoreReviewAdministrationError(response.status, payload.error?.message ?? "L’administration des avis est indisponible.");
  }
  return { reviews: payload.data, summary: payload.meta.summary, pagination: payload.meta.pagination };
}
