import "server-only";

import { cookies, headers } from "next/headers";

import type { ProfessionalNetworkWorkspaceData, RelationshipEnvelope } from "@/lib/relationship-types";

export class RelationshipSessionError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

const api = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function getProfessionalNetworkWorkspace(): Promise<ProfessionalNetworkWorkspaceData> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const response = await fetch(`${api}/api/v3/me/network`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as RelationshipEnvelope<ProfessionalNetworkWorkspaceData>;
  if (!response.ok || !payload.success || !payload.data) throw new RelationshipSessionError(response.status, payload.error?.message ?? "Le réseau professionnel est temporairement indisponible.");
  return payload.data;
}
