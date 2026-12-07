import "server-only";

import { cookies, headers } from "next/headers";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8081").replace(/\/$/, "");

export interface AdminCourseFilterOption {
  public_id: string;
  legacy_id: number;
  display_order: number;
  title: string;
  usage_count: number;
}

export interface AdminCourseFilter {
  public_id: string;
  legacy_id: number;
  category_id: string;
  category_title: string;
  category_slug: string;
  locale: string;
  title: string;
  version: number;
  option_count: number;
  usage_count: number;
  options: AdminCourseFilterOption[];
  created_at: string;
  updated_at: string;
}

export interface CourseFilterCategoryOption {
  public_id: string;
  legacy_id: number;
  title: string;
  slug: string;
  enabled: boolean;
}

export interface CourseFilterAdministrationPage {
  filters: AdminCourseFilter[];
  categories: CourseFilterCategoryOption[];
  pagination: { current_page: number; last_page: number; per_page: number; total: number };
}

interface Envelope<T> {
  success?: boolean;
  data?: T;
  meta?: { pagination?: CourseFilterAdministrationPage["pagination"] };
  error?: { message?: string };
}

export class CourseFilterAdministrationError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

export async function getCourseFilterAdministration(search: string, category: string, page: number): Promise<CourseFilterAdministrationPage> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const commonHeaders = { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" };
  const query = new URLSearchParams({ search, category, page: String(page), per_page: "12", locale: "fr" });
  const [filtersResponse, categoriesResponse] = await Promise.all([
    fetch(`${apiBaseURL}/api/v3/admin/course-filters?${query}`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
    fetch(`${apiBaseURL}/api/v3/admin/course-filters/category-options?locale=fr`, { headers: commonHeaders, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
  ]);
  const [filtersPayload, categoriesPayload] = await Promise.all([
    filtersResponse.json() as Promise<Envelope<AdminCourseFilter[]>>,
    categoriesResponse.json() as Promise<Envelope<CourseFilterCategoryOption[]>>,
  ]);
  if (!filtersResponse.ok || !filtersPayload.success || !filtersPayload.data || !filtersPayload.meta?.pagination) {
    throw new CourseFilterAdministrationError(filtersResponse.status, filtersPayload.error?.message ?? "L’administration des filtres pédagogiques est indisponible.");
  }
  if (!categoriesResponse.ok || !categoriesPayload.success || !categoriesPayload.data) {
    throw new CourseFilterAdministrationError(categoriesResponse.status, categoriesPayload.error?.message ?? "Les catégories pédagogiques sont indisponibles.");
  }
  return { filters: filtersPayload.data, categories: categoriesPayload.data, pagination: filtersPayload.meta.pagination };
}
