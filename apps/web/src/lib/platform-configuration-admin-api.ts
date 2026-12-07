import { cookies, headers } from "next/headers";

import type { PublicPlatformConfiguration } from "@/lib/platform-configuration";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8080").replace(/\/$/, "");

export interface AdminPlatformConfiguration {
  version: number;
  updated_at: string;
  updated_by?: string;
  reused?: boolean;
  configuration: PublicPlatformConfiguration;
}

interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string } }

export class PlatformConfigurationAdminError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

export async function getAdminPlatformConfiguration(): Promise<AdminPlatformConfiguration> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const response = await fetch(`${apiBaseURL}/api/v3/admin/configuration/public?locale=fr`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as Envelope<AdminPlatformConfiguration>;
  if (!response.ok || !payload.success || !payload.data) throw new PlatformConfigurationAdminError(response.status, payload.error?.message ?? "La configuration de la plateforme est indisponible.");
  return payload.data;
}
