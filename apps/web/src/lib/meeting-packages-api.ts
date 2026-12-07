import "server-only";

import { cookies, headers } from "next/headers";

import type { MeetingPackageEnvelope, MeetingPackageSalesFilters, MeetingPackageSalesView, MeetingPackageSalesWorkspaceData, MeetingPackageSessionWorkspaceData, MeetingPackageWorkspaceData } from "@/lib/meeting-packages-types";

export class MeetingPackageSessionError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function getMeetingPackages(): Promise<MeetingPackageWorkspaceData> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const response = await fetch(`${apiBaseURL}/api/v3/me/meeting-packages`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as MeetingPackageEnvelope<MeetingPackageWorkspaceData>;
  if (!response.ok || !payload.success || !payload.data) throw new MeetingPackageSessionError(response.status, payload.error?.message ?? "Les forfaits sont temporairement indisponibles.");
  return payload.data;
}

export async function getMeetingPackageSales(view: MeetingPackageSalesView, filters: MeetingPackageSalesFilters): Promise<MeetingPackageSalesWorkspaceData> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(filters)) if (value !== "" && !(key === "page" && value === 1)) query.set(key, String(value));
  const response = await fetch(`${apiBaseURL}/api/v3/me/meeting-package-sales/${view}?${query}`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store", signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as MeetingPackageEnvelope<MeetingPackageSalesWorkspaceData>;
  if (!response.ok || !payload.success || !payload.data) throw new MeetingPackageSessionError(response.status, payload.error?.message ?? "Les forfaits sont temporairement indisponibles.");
  return payload.data;
}

export async function getMeetingPackageSessions(view: MeetingPackageSalesView, sale: string): Promise<MeetingPackageSessionWorkspaceData> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const response = await fetch(`${apiBaseURL}/api/v3/me/meeting-package-sales/${view}/${encodeURIComponent(sale)}/sessions`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store", signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as MeetingPackageEnvelope<MeetingPackageSessionWorkspaceData>;
  if (!response.ok || !payload.success || !payload.data) throw new MeetingPackageSessionError(response.status, payload.error?.message ?? "Les séances sont temporairement indisponibles.");
  return payload.data;
}
