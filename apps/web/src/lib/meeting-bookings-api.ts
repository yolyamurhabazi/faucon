import "server-only";

import { cookies, headers } from "next/headers";

import type { MeetingBookingEnvelope, MeetingBookingFilters, MeetingBookingView, MeetingBookingWorkspaceData } from "@/lib/meeting-bookings-types";

export class MeetingBookingSessionError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function getMeetingBookings(view: MeetingBookingView, filters: Partial<MeetingBookingFilters> = {}): Promise<MeetingBookingWorkspaceData> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const query = new URLSearchParams({ per_page: "12", page: String(filters.page ?? 1) });
  for (const [key, value] of Object.entries(filters)) if (key !== "page" && String(value ?? "").trim()) query.set(key, String(value).trim());
  const response = await fetch(`${apiBaseURL}/api/v3/me/meeting-bookings/${view}?${query}`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as MeetingBookingEnvelope<MeetingBookingWorkspaceData>;
  if (!response.ok || !payload.success || !payload.data) throw new MeetingBookingSessionError(response.status, payload.error?.message ?? "Les rendez-vous sont temporairement indisponibles.");
  return payload.data;
}
