import "server-only";

import { cookies, headers } from "next/headers";

import type { SocialEnvelope, SocialFeedData, SocialInitialData, SocialPost } from "@/lib/social-types";

export class SocialAPIError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

async function socialRequest<T>(path: string): Promise<SocialEnvelope<T>> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const response = await fetch(`${apiBaseURL}${path}`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as SocialEnvelope<T>;
  if (!response.ok || !payload.success || !payload.data) throw new SocialAPIError(response.status, payload.error?.message ?? "Le réseau professionnel est temporairement indisponible.");
  return payload;
}

export async function getSocialFeed(tab = "for_you", search = ""): Promise<SocialInitialData> {
  const query = new URLSearchParams({ tab, limit: "12" });
  if (search.trim()) query.set("search", search.trim());
  const payload = await socialRequest<SocialFeedData>(`/api/v3/social/feed?${query}`);
  return { feed: payload.data!, authenticated: payload.meta?.authenticated === true };
}

export async function getSocialPost(publicID: string): Promise<{ post: SocialPost; authenticated: boolean }> {
  const payload = await socialRequest<{ post: SocialPost }>(`/api/v3/social/posts/${encodeURIComponent(publicID)}`);
  return { post: payload.data!.post, authenticated: payload.meta?.authenticated === true };
}
