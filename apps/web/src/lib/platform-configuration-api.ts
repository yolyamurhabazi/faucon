import "server-only";

import { cache } from "react";

import { fallbackPlatformConfiguration, type PublicPlatformConfiguration } from "@/lib/platform-configuration";

interface APIEnvelope<T> { success: boolean; data?: T; error?: { message?: string } }
const apiBaseURL = process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081";

export const getPublicPlatformConfiguration = cache(async (): Promise<PublicPlatformConfiguration> => {
  try {
    const response = await fetch(`${apiBaseURL}/api/v3/configuration/public?locale=fr`, {
      headers: { Accept: "application/json", "Accept-Language": "fr" },
      next: { revalidate: 300 },
      signal: AbortSignal.timeout(5_000),
    });
    const payload = (await response.json()) as APIEnvelope<PublicPlatformConfiguration>;
    if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? `Configuration API returned ${response.status}`);
    return payload.data;
  } catch {
    return fallbackPlatformConfiguration;
  }
});
