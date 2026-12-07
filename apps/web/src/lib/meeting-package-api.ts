import "server-only";

import { cookies } from "next/headers";

export interface PublicMeetingPackage {
  public_id: string;
  title: string;
  icon_url?: string;
  creator: { public_id: string; name: string; username?: string; avatar_url?: string; profile_url?: string };
  duration_quantity: number;
  duration_unit: "day" | "week" | "month" | "year";
  session_count: number;
  session_duration_minutes: number;
  currency: string;
  price_minor: number;
  original_price_minor: number;
  discount_percent: number;
  sales_count: number;
  created_at: string;
}

export interface MeetingPackagePagination { current_page: number; last_page: number; per_page: number; total: number }
export type MeetingPackageSearchParameters = Record<string, string | string[] | undefined>;
interface APIResponse<T> { success: boolean; data?: T; error?: { message?: string }; meta?: { pagination?: MeetingPackagePagination } }

const apiBaseURL = process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081";
const accepted = ["search", "q", "pricing", "sort", "page", "per_page"] as const;

export function normalizedMeetingPackageParameters(source: MeetingPackageSearchParameters) {
  const parameters = new URLSearchParams();
  for (const key of accepted) {
    const raw = source[key];
    const value = Array.isArray(raw) ? raw[0] : raw;
    if (typeof value === "string" && value.trim()) parameters.set(key, value.trim().slice(0, 200));
  }
  parameters.set("locale", "fr");
  parameters.set("per_page", parameters.get("per_page") ?? "12");
  return parameters;
}

export async function getMeetingPackageCatalog(source: MeetingPackageSearchParameters) {
  const parameters = normalizedMeetingPackageParameters(source);
  const session = (await cookies()).get("lms_session_v3")?.value;
  const headers: Record<string, string> = { Accept: "application/json", "Accept-Language": "fr" };
  if (session) headers.Cookie = `lms_session_v3=${session}`;
  const response = await fetch(`${apiBaseURL}/api/v3/meeting-packages?${parameters}`, { headers, cache: "no-store", signal: AbortSignal.timeout(5_000) });
  const payload = await response.json() as APIResponse<PublicMeetingPackage[]>;
  if (!response.ok || !payload.success || !payload.meta?.pagination) throw new Error(payload.error?.message ?? `Meeting package API returned ${response.status}`);
  return { packages: payload.data ?? [], pagination: payload.meta.pagination };
}

export function meetingPackageAssetURL(path?: string) {
  if (!path) return "";
  if (/^https?:\/\//i.test(path)) return path;
  return `/${path.replace(/^\/+/, "")}`;
}
