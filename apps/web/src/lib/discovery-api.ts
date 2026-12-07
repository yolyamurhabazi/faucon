import "server-only";

import { cookies, headers } from "next/headers";

import type { GlobalSearchEnvelope, GlobalSearchPage } from "@/lib/discovery-types";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export function emptyGlobalSearch(query = ""): GlobalSearchPage {
  return { query, total: 0, groups: [] };
}

export async function getGlobalSearch(query: string): Promise<GlobalSearchPage> {
  const normalized = query.trim().slice(0, 200);
  if ([...normalized].length < 2) return emptyGlobalSearch(normalized);
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const parameters = new URLSearchParams({ q: normalized, locale: "fr", per_type: "6" });
  const response = await fetch(`${apiBaseURL}/api/v3/search?${parameters}`, {
    headers: {
      Accept: "application/json",
      Cookie: cookieStore.toString(),
      "Accept-Language": requestHeaders.get("accept-language") ?? "fr",
    },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = (await response.json()) as GlobalSearchEnvelope;
  if (!response.ok || !payload.success || !payload.data) {
    throw new Error(payload.error?.message ?? "La recherche globale est temporairement indisponible.");
  }
  return payload.data;
}

