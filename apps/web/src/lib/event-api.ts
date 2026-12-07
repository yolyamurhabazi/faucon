import "server-only";

import type { CommunityEvent, EventAPIEnvelope, EventCategory, EventSearchParameters } from "@/lib/event-types";

export class EventNotFoundError extends Error {}

const apiBaseURL = process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081";
const acceptedFilters = ["search", "q", "type", "timing", "category", "sort", "page", "per_page"] as const;

export function normalizedEventParameters(source: EventSearchParameters) {
  const parameters = new URLSearchParams();
  for (const key of acceptedFilters) {
    const raw = source[key];
    const value = Array.isArray(raw) ? raw[0] : raw;
    if (typeof value === "string" && value.trim() !== "") parameters.set(key, value.trim().slice(0, 255));
  }
  parameters.set("locale", "fr");
  parameters.set("per_page", parameters.get("per_page") ?? "9");
  return parameters;
}

export async function getEventCatalog(source: EventSearchParameters) {
  const parameters = normalizedEventParameters(source);
  const payload = await requestEventAPI<CommunityEvent[]>(`/api/v3/events?${parameters.toString()}`);
  if (!payload.meta?.pagination) throw new Error("Event API omitted pagination metadata");
  return { events: payload.data ?? [], pagination: payload.meta.pagination };
}

export async function getEventCategories() {
  return (await requestEventAPI<EventCategory[]>("/api/v3/events/categories?locale=fr")).data ?? [];
}

export async function getEvent(identifier: string) {
  const payload = await requestEventAPI<CommunityEvent>(`/api/v3/events/${encodeURIComponent(identifier)}?locale=fr`);
  if (!payload.data) throw new EventNotFoundError("Event not found");
  return payload.data;
}

export function eventAssetURL(path?: string) {
  if (!path) return "";
  if (/^https?:\/\//i.test(path)) return path;
  return `/${path.replace(/^\/+/, "")}`;
}

async function requestEventAPI<T>(path: string): Promise<EventAPIEnvelope<T>> {
  const response = await fetch(`${apiBaseURL}${path}`, { headers: { Accept: "application/json", "Accept-Language": "fr" }, cache: "no-store", signal: AbortSignal.timeout(5_000) });
  const payload = (await response.json()) as EventAPIEnvelope<T>;
  if (response.status === 404) throw new EventNotFoundError(payload.error?.message ?? "Event not found");
  if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? `Event API returned ${response.status}`);
  return payload;
}
