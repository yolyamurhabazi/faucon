import "server-only";

import { cookies, headers } from "next/headers";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8081").replace(/\/$/, "");

export interface AdminLearningCategory {
  public_id: string;
  legacy_id: number;
  parent_id?: string;
  parent_title?: string;
  slug: string;
  enabled: boolean;
  display_order: number;
  icon?: string;
  secondary_icon?: string;
  cover_image?: string;
  overlay_image?: string;
  locale: string;
  title: string;
  subtitle?: string;
  seo_title?: string;
  seo_content?: string;
  version: number;
  child_count: number;
  usage_count: number;
  created_at: string;
  updated_at: string;
}

export interface CategoryAdministrationPage {
  categories: AdminLearningCategory[];
  pagination: { current_page: number; last_page: number; per_page: number; total: number };
}

interface Envelope {
  success?: boolean;
  data?: AdminLearningCategory[];
  meta?: { pagination?: CategoryAdministrationPage["pagination"] };
  error?: { message?: string };
}

export class CategoryAdministrationError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

export async function getCategoryAdministration(search: string, enabled: "" | "true" | "false", page: number): Promise<CategoryAdministrationPage> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const query = new URLSearchParams({ search, enabled, page: String(page), per_page: "12", locale: "fr" });
  const response = await fetch(`${apiBaseURL}/api/v3/admin/categories?${query}`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as Envelope;
  if (!response.ok || !payload.success || !payload.data || !payload.meta?.pagination) {
    throw new CategoryAdministrationError(response.status, payload.error?.message ?? "L’administration des catégories est indisponible.");
  }
  return { categories: payload.data, pagination: payload.meta.pagination };
}
