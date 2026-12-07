import "server-only";

import { cookies, headers } from "next/headers";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8081").replace(/\/$/, "");

export interface JobCategoryTranslation {
  locale: string;
  title: string;
  subtitle?: string;
  bottom_seo_title?: string;
  bottom_seo_description?: string;
}

export interface AdminJobSubCategory {
  public_id: string;
  legacy_id?: number | null;
  display_order: number;
  icon_path?: string;
  active: boolean;
  title?: string;
  subtitle?: string;
  job_count: number;
  translations?: JobCategoryTranslation[];
}

export interface AdminJobCategory {
  public_id: string;
  legacy_id?: number | null;
  display_order: number;
  icon_path?: string;
  active: boolean;
  title?: string;
  subtitle?: string;
  bottom_seo_title?: string;
  bottom_seo_description?: string;
  job_count: number;
  sub_category_count: number;
  job_count_with_sub_categories: number;
  version: number;
  created_at: string;
  updated_at: string;
  translations?: JobCategoryTranslation[];
  sub_categories?: AdminJobSubCategory[];
}

export interface JobCategorySummary {
  roots: number;
  sub_categories: number;
  active: number;
  inactive: number;
  unused: number;
}

export interface JobCategoryPagination {
  current_page: number;
  last_page: number;
  per_page: number;
  total: number;
}

export interface JobCategoryAdministrationPage {
  categories: AdminJobCategory[];
  summary: JobCategorySummary;
  pagination: JobCategoryPagination;
  search: string;
  // detail est la catégorie qu'un ancien lien d'édition désignait, chargée au
  // rendu : les redirections 308 des URL `/admin/jobs/categories/{id}/edit`
  // ouvrent ainsi la bonne fiche sans aller-retour côté navigateur.
  detail: AdminJobCategory | null;
  mode: string;
}

interface Envelope<T> {
  success?: boolean;
  data?: T;
  meta?: { pagination?: JobCategoryPagination; summary?: JobCategorySummary };
  error?: { message?: string };
}

export class JobCategoryAdministrationError extends Error {
  constructor(public readonly status: number, message: string) {
    super(message);
    this.name = "JobCategoryAdministrationError";
  }
}

export async function getJobCategoryAdministration(search: string, page: number, detailID: string, mode: string): Promise<JobCategoryAdministrationPage> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const commonHeaders = {
    Accept: "application/json",
    Cookie: cookieStore.toString(),
    "Accept-Language": requestHeaders.get("accept-language") ?? "fr",
  };
  const query = new URLSearchParams({ search, page: String(page), per_page: "10", locale: "fr" });
  const requests = [fetch(`${apiBaseURL}/api/v3/admin/job-categories?${query}`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(10_000) })];
  if (detailID) {
    requests.push(fetch(`${apiBaseURL}/api/v3/admin/job-categories/${detailID}?locale=fr`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(10_000) }));
  }
  const [listing, detailResponse] = await Promise.all(requests);
  const payload = await listing.json().catch(() => ({})) as Envelope<AdminJobCategory[]>;
  if (!listing.ok || !payload.success || !payload.data || !payload.meta?.pagination || !payload.meta.summary) {
    throw new JobCategoryAdministrationError(listing.status, payload.error?.message ?? "L’administration des catégories d’offres est indisponible.");
  }
  let detail: AdminJobCategory | null = null;
  if (detailResponse?.ok) {
    const detailPayload = await detailResponse.json().catch(() => ({})) as Envelope<AdminJobCategory>;
    if (detailPayload.success && detailPayload.data) detail = detailPayload.data;
  }
  return { categories: payload.data, summary: payload.meta.summary, pagination: payload.meta.pagination, search, detail, mode };
}
