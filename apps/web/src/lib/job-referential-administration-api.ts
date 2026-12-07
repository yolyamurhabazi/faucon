import "server-only";

import { cookies, headers } from "next/headers";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8081").replace(/\/$/, "");

// Les deux référentiels d'offres sont jumeaux : même fiche, même formulaire,
// deux permissions distinctes. Le `slug` est le seul paramètre qui les sépare.
export type JobReferentialSlug = "employment-types" | "experience-levels";

export interface JobReferentialTranslation {
  locale: string;
  title: string;
}

export interface AdminJobReferentialEntry {
  public_id: string;
  legacy_id?: number | null;
  icon_path: string;
  active: boolean;
  title?: string;
  job_count: number;
  version: number;
  created_at: string;
  updated_at: string;
  translations?: JobReferentialTranslation[];
}

export interface JobReferentialSummary {
  total: number;
  active: number;
  inactive: number;
  unused: number;
}

export interface JobReferentialPagination {
  current_page: number;
  last_page: number;
  per_page: number;
  total: number;
}

export interface JobReferentialAdministrationPage {
  slug: JobReferentialSlug;
  entries: AdminJobReferentialEntry[];
  summary: JobReferentialSummary;
  pagination: JobReferentialPagination;
  search: string;
  detail: AdminJobReferentialEntry | null;
  mode: string;
}

interface Envelope<T> {
  success?: boolean;
  data?: T;
  meta?: { pagination?: JobReferentialPagination; summary?: JobReferentialSummary };
  error?: { message?: string };
}

export class JobReferentialAdministrationError extends Error {
  constructor(public readonly status: number, message: string) {
    super(message);
    this.name = "JobReferentialAdministrationError";
  }
}

export async function getJobReferentialAdministration(slug: JobReferentialSlug, search: string, page: number, detailID: string, mode: string): Promise<JobReferentialAdministrationPage> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const commonHeaders = {
    Accept: "application/json",
    Cookie: cookieStore.toString(),
    "Accept-Language": requestHeaders.get("accept-language") ?? "fr",
  };
  const query = new URLSearchParams({ search, page: String(page), per_page: "10", locale: "fr" });
  const requests = [fetch(`${apiBaseURL}/api/v3/admin/job-${slug}?${query}`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(10_000) })];
  if (detailID) {
    requests.push(fetch(`${apiBaseURL}/api/v3/admin/job-${slug}/${detailID}?locale=fr`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(10_000) }));
  }
  const [listing, detailResponse] = await Promise.all(requests);
  const payload = await listing.json().catch(() => ({})) as Envelope<AdminJobReferentialEntry[]>;
  if (!listing.ok || !payload.success || !payload.data || !payload.meta?.pagination || !payload.meta.summary) {
    throw new JobReferentialAdministrationError(listing.status, payload.error?.message ?? "Le référentiel des offres est indisponible.");
  }
  let detail: AdminJobReferentialEntry | null = null;
  if (detailResponse?.ok) {
    const detailPayload = await detailResponse.json().catch(() => ({})) as Envelope<AdminJobReferentialEntry>;
    if (detailPayload.success && detailPayload.data) detail = detailPayload.data;
  }
  return { slug, entries: payload.data, summary: payload.meta.summary, pagination: payload.meta.pagination, search, detail, mode };
}
