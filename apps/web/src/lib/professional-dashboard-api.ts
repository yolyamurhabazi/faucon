import "server-only";

import { cookies, headers } from "next/headers";

import type { ProfessionalDashboardData, ProfessionalDashboardEnvelope } from "@/lib/professional-dashboard-types";

export class ProfessionalDashboardSessionError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function getProfessionalDashboard(): Promise<ProfessionalDashboardData> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const response = await fetch(`${apiBaseURL}/api/v3/me/professional/dashboard`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as ProfessionalDashboardEnvelope<ProfessionalDashboardData>;
  if (!response.ok || !payload.success || !payload.data) {
    throw new ProfessionalDashboardSessionError(response.status, payload.error?.message ?? "Le tableau de bord professionnel est temporairement indisponible.");
  }
  return payload.data;
}
