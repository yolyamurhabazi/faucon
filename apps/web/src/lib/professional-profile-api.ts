import "server-only";

import { cookies, headers } from "next/headers";

import type { ProfessionalProfileEditorData, ProfessionalProfileEnvelope } from "@/lib/professional-profile-types";

export class ProfessionalProfileSessionError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function getProfessionalProfileEditor(): Promise<ProfessionalProfileEditorData> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const response = await fetch(`${apiBaseURL}/api/v3/me/professional/profile`, { headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" }, cache: "no-store", signal: AbortSignal.timeout(10_000) });
  const payload = await response.json() as ProfessionalProfileEnvelope<ProfessionalProfileEditorData>;
  if (!response.ok || !payload.success || !payload.data) throw new ProfessionalProfileSessionError(response.status, payload.error?.message ?? "Le portfolio est temporairement indisponible.");
  return payload.data;
}
