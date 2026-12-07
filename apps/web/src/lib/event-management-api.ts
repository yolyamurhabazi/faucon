import "server-only";

import { cookies, headers } from "next/headers";

export interface EventAuthoringCategory { public_id: string; title: string }
export interface EventAuthoringOptions { categories: EventAuthoringCategory[]; currencies: string[]; types: ("online" | "in_person")[]; timezones: string[] }
export interface ManagedEventTicket { public_id?: string; title: string; description: string; options: string[]; icon: string; price_minor: number; currency: string; capacity?: number | null; reward_points?: number | null; discount_percent?: number | null; discount_starts_at?: string | null; discount_ends_at?: string | null; enabled: boolean; display_order?: number }
export interface ManagedEventSpeaker { public_id?: string; name: string; job_title: string; description: string; image: string; external_url: string; enabled: boolean; display_order?: number }
export interface ManagedEventLocation { address: string; zip_code: string }
export interface ManagedEvent {
  public_id: string; slug: string; status: "draft" | "pending" | "published" | "rejected" | "unpublished" | "canceled";
  type: "online" | "in_person"; title: string; subtitle: string; summary: string; description: string; seo_description: string;
  category?: EventAuthoringCategory; thumbnail: string; cover: string; demo_video: string; demo_video_source: string;
  capacity?: number | null; purchase_limit?: number | null; duration_minutes?: number | null; starts_at?: string | null; ends_at?: string | null;
  sales_end_at?: string | null; timezone: string; private: boolean; countdown_enabled: boolean; countdown_reference: string;
  support: boolean; certificate: boolean; currency: string; reviewer_message: string; tickets: ManagedEventTicket[];
  speakers: ManagedEventSpeaker[]; location?: ManagedEventLocation | null; sales_count: number; can_edit: boolean; can_submit: boolean;
  editor_path: string; public_path: string; submitted_at?: string | null; published_at?: string | null; created_at: string; updated_at: string;
}
export interface ManagedEventPage { items: ManagedEvent[]; pagination: { total: number; current_page: number; last_page: number; per_page: number } }
interface Envelope<T> { success: boolean; data?: T; error?: { message?: string }; meta?: { pagination?: ManagedEventPage["pagination"] } }
export class EventManagementError extends Error { constructor(public readonly status: number, message: string) { super(message); } }

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function getManagedEvents(filters: { status?: string; search?: string; page?: number } = {}): Promise<ManagedEventPage> {
  const query = new URLSearchParams({ status: filters.status ?? "", search: filters.search ?? "", page: String(filters.page ?? 1), per_page: "12", locale: "fr" });
  const payload = await request<ManagedEvent[]>(`/api/v3/me/events?${query}`);
  return { items: payload.data ?? [], pagination: payload.meta?.pagination ?? { total: 0, current_page: 1, last_page: 1, per_page: 12 } };
}
export async function getEventAuthoringOptions() { return requireData(await request<EventAuthoringOptions>("/api/v3/me/events/options?locale=fr")); }
export async function getManagedEvent(identifier: string) { return requireData(await request<ManagedEvent>(`/api/v3/me/events/${encodeURIComponent(identifier)}/editor?locale=fr`)); }
export async function getEventModeration(filters: { status?: string; search?: string; page?: number } = {}): Promise<ManagedEventPage> {
  const query = new URLSearchParams({ status: filters.status ?? "pending", search: filters.search ?? "", page: String(filters.page ?? 1), per_page: "12", locale: "fr" });
  const payload = await request<ManagedEvent[]>(`/api/v3/admin/events/moderation?${query}`);
  return { items: payload.data ?? [], pagination: payload.meta?.pagination ?? { total: 0, current_page: 1, last_page: 1, per_page: 12 } };
}

async function request<T>(path: string): Promise<Envelope<T>> {
  const cookieStore = await cookies(), requestHeaders = await headers();
  const response = await fetch(`${apiBaseURL}${path}`, { headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" }, cache: "no-store", signal: AbortSignal.timeout(10_000) });
  const payload = await response.json() as Envelope<T>;
  if (!response.ok || !payload.success) throw new EventManagementError(response.status, payload.error?.message ?? "La gestion des événements est indisponible.");
  return payload;
}
function requireData<T>(payload: Envelope<T>): T { if (!payload.data) throw new EventManagementError(502, "La réponse événementielle est incomplète."); return payload.data; }
