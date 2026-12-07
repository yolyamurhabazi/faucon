import "server-only";

import { cookies, headers } from "next/headers";

import type { StartupWorkspaceData, StartupWorkspaceEnvelope } from "@/lib/startup-workspace-types";

export class StartupWorkspaceSessionError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function getStartupWorkspace(): Promise<StartupWorkspaceData> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const response = await fetch(`${apiBaseURL}/api/v3/me/startups`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as StartupWorkspaceEnvelope<StartupWorkspaceData>;
  if (!response.ok || !payload.success || !payload.data) throw new StartupWorkspaceSessionError(response.status, payload.error?.message ?? "L’espace startups est temporairement indisponible.");
  return payload.data;
}
