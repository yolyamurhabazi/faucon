import "server-only";

import { cookies, headers } from "next/headers";

import type { MeetingSettingsEnvelope, MeetingSettingsWorkspaceData } from "@/lib/meeting-settings-types";

export class MeetingSettingsSessionError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function getMeetingSettings(): Promise<MeetingSettingsWorkspaceData> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const response = await fetch(`${apiBaseURL}/api/v3/me/meeting-settings`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as MeetingSettingsEnvelope<MeetingSettingsWorkspaceData>;
  if (!response.ok || !payload.success || !payload.data) throw new MeetingSettingsSessionError(response.status, payload.error?.message ?? "La configuration des rendez-vous est temporairement indisponible.");
  return payload.data;
}
