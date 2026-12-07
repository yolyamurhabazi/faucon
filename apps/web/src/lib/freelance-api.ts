import "server-only";

import { cookies, headers } from "next/headers";

import type { FreelanceEnvelope, FreelanceWorkspaceData } from "@/lib/freelance-types";

export class FreelanceSessionError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function getFreelanceWorkspace(page = 1): Promise<FreelanceWorkspaceData> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const response = await fetch(`${apiBaseURL}/api/v3/me/freelance?page=${Math.max(1, page)}&per_page=12`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as FreelanceEnvelope<FreelanceWorkspaceData>;
  if (!response.ok || !payload.success || !payload.data) {
    throw new FreelanceSessionError(response.status, payload.error?.message ?? "L’espace freelance est temporairement indisponible.");
  }
  return payload.data;
}
