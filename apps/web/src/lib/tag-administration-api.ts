import "server-only";

import { cookies, headers } from "next/headers";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8081").replace(/\/$/, "");

export interface AdminContentTag {
  public_id: string;
  legacy_id: number;
  title: string;
  version: number;
  usage_count: number;
  created_at: string;
  updated_at: string;
}

export interface TagAdministrationPage {
  tags: AdminContentTag[];
  pagination: { current_page: number; last_page: number; per_page: number; total: number };
}

interface Envelope<T> {
  success?: boolean;
  data?: T;
  meta?: { pagination?: TagAdministrationPage["pagination"] };
  error?: { message?: string };
}

export class TagAdministrationError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

export async function getTagAdministration(search: string, page: number): Promise<TagAdministrationPage> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const query = new URLSearchParams({ search, page: String(page), per_page: "12" });
  const response = await fetch(`${apiBaseURL}/api/v3/admin/tags?${query}`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as Envelope<AdminContentTag[]>;
  if (!response.ok || !payload.success || !payload.data || !payload.meta?.pagination) {
    throw new TagAdministrationError(response.status, payload.error?.message ?? "L’administration des tags est indisponible.");
  }
  return { tags: payload.data, pagination: payload.meta.pagination };
}
