import "server-only";

import { cookies } from "next/headers";

import type { Forum, ForumEnvelope, ForumHome, ForumSearchParameters, ForumTopic, ForumTopicDetail } from "@/lib/forum-types";

export class ForumNotFoundError extends Error {}

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const acceptedFilters = ["search", "sort", "page", "per_page"] as const;

export function normalizedForumParameters(source: ForumSearchParameters, defaultPerPage = 12) {
  const parameters = new URLSearchParams();
  for (const key of acceptedFilters) {
    const raw = source[key];
    const value = Array.isArray(raw) ? raw[0] : raw;
    if (typeof value === "string" && value.trim() !== "") parameters.set(key, value.trim().slice(0, 255));
  }
  parameters.set("locale", "fr");
  parameters.set("per_page", parameters.get("per_page") ?? String(defaultPerPage));
  return parameters;
}

export async function getForumHome() {
  return requireData(await requestForumAPI<ForumHome>("/api/v3/forums?locale=fr"));
}

export async function getForumTopics(identifier: string, source: ForumSearchParameters) {
  const parameters = normalizedForumParameters(source);
  const payload = await requestForumAPI<ForumTopic[]>(`/api/v3/forums/${encodeURIComponent(identifier)}/topics?${parameters}`);
  if (!payload.meta?.pagination) throw new Error("Forum API omitted pagination metadata");
  return { topics: payload.data ?? [], pagination: payload.meta.pagination };
}

export async function searchForumTopics(source: ForumSearchParameters) {
  const parameters = normalizedForumParameters(source);
  const payload = await requestForumAPI<ForumTopic[]>(`/api/v3/forums/search?${parameters}`);
  if (!payload.meta?.pagination) throw new Error("Forum API omitted pagination metadata");
  return { topics: payload.data ?? [], pagination: payload.meta.pagination };
}

export async function getForumTopic(forum: string, topic: string, source: ForumSearchParameters = {}) {
  const parameters = normalizedForumParameters(source, 20);
  return requireData(await requestForumAPI<ForumTopicDetail>(`/api/v3/forums/${encodeURIComponent(forum)}/topics/${encodeURIComponent(topic)}/posts?${parameters}`));
}

export function findForum(forums: Forum[], identifier: string): Forum | undefined {
  for (const forum of forums) {
    if (forum.slug === identifier || forum.public_id === identifier) return forum;
    const nested = findForum(forum.subforums, identifier);
    if (nested) return nested;
  }
}

async function requestForumAPI<T>(path: string): Promise<ForumEnvelope<T>> {
  const cookieStore = await cookies();
  const cookie = cookieStore.getAll().map((item) => `${item.name}=${item.value}`).join("; ");
  const response = await fetch(`${apiBaseURL}${path}`, {
    headers: { Accept: "application/json", "Accept-Language": "fr", ...(cookie ? { Cookie: cookie } : {}) },
    cache: "no-store",
    signal: AbortSignal.timeout(5_000),
  });
  const payload = (await response.json()) as ForumEnvelope<T>;
  if (response.status === 404) throw new ForumNotFoundError(payload.error?.message ?? "Forum not found");
  if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? `Forum API returned ${response.status}`);
  return payload;
}

function requireData<T>(payload: ForumEnvelope<T>) {
  if (payload.data === undefined) throw new Error("Forum API omitted response data");
  return payload.data;
}
