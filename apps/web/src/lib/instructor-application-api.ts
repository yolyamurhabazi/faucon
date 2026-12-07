import "server-only";

import { cookies, headers } from "next/headers";

import type { InstructorApplicationEnvelope, InstructorApplicationWorkspaceData } from "@/lib/instructor-application-types";

export class InstructorApplicationSessionError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function getInstructorApplication(): Promise<InstructorApplicationWorkspaceData> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const response = await fetch(`${apiBaseURL}/api/v3/me/instructor-application`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as InstructorApplicationEnvelope<InstructorApplicationWorkspaceData>;
  if (!response.ok || !payload.success || !payload.data) throw new InstructorApplicationSessionError(response.status, payload.error?.message ?? "La candidature formateur est temporairement indisponible.");
  return payload.data;
}
