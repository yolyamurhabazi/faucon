import "server-only";

import { cookies } from "next/headers";

export interface PublicMeetingSlot {
  public_id: string;
  meeting_type: "all" | "online" | "in_person";
  start_time: string;
  end_time: string;
  time_label: string;
  description?: string;
  duration_minutes: number;
  online_price_minor?: number;
  in_person_price_minor?: number;
  available_types: Array<"online" | "in_person">;
}

export interface PublicMeetingAvailability {
  instructor: { public_id: string; username: string; name: string; headline?: string; bio?: string; avatar_url?: string; profile_url: string };
  settings: {
    public_id: string; currency: string; timezone: string; online_amount_minor: number; discount_percent?: number;
    in_person: boolean; in_person_amount_minor?: number; group_meeting: boolean;
    online_group_min_students?: number; online_group_max_students?: number; online_group_amount_minor?: number;
    in_person_group_min_students?: number; in_person_group_max_students?: number; in_person_group_amount_minor?: number;
    packages_enabled: boolean;
  };
  selected_date: string;
  minimum_date: string;
  maximum_date: string;
  day_label: string;
  slots: PublicMeetingSlot[];
  is_owner: boolean;
}

interface Envelope<T> { success?: boolean; data?: T; error?: { code?: string; message?: string } }
const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export class PublicMeetingAPIError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

export async function getPublicMeetingAvailability(username: string, date = "") {
  const session = (await cookies()).get("lms_session_v3")?.value;
  const headers: Record<string, string> = { Accept: "application/json", "Accept-Language": "fr" };
  if (session) headers.Cookie = `lms_session_v3=${session}`;
  const parameters = new URLSearchParams();
  if (/^\d{4}-\d{2}-\d{2}$/.test(date)) parameters.set("date", date);
  const response = await fetch(`${apiBaseURL}/api/v3/instructors/${encodeURIComponent(username)}/meetings${parameters.size ? `?${parameters}` : ""}`, { headers, cache: "no-store", signal: AbortSignal.timeout(7_000) });
  let payload: Envelope<PublicMeetingAvailability> = {};
  try { payload = await response.json() as Envelope<PublicMeetingAvailability>; } catch { /* normalized below */ }
  if (!response.ok || !payload.success || !payload.data) throw new PublicMeetingAPIError(response.status, payload.error?.message ?? "Les disponibilités sont temporairement indisponibles.");
  return payload.data;
}

export function publicMeetingAssetURL(path?: string) {
  if (!path) return "";
  return /^https?:\/\//i.test(path) ? path : `/${path.replace(/^\/+/, "")}`;
}
