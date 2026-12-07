import "server-only";

import { cookies, headers } from "next/headers";

import type { ManagedProject, ProjectEnvelope, ProjectWorkspaceData } from "@/lib/project-workspace-types";

export class ProjectWorkspaceSessionError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function getProjectWorkspace(page = 1): Promise<ProjectWorkspaceData> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const response = await fetch(`${apiBaseURL}/api/v3/me/projects?page=${Math.max(1, page)}&per_page=12`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as ProjectEnvelope<ManagedProject[]>;
  if (!response.ok || !payload.success || !payload.data || !payload.meta?.pagination) {
    throw new ProjectWorkspaceSessionError(response.status, payload.error?.message ?? "L’espace projets est temporairement indisponible.");
  }
  return { projects: payload.data, pagination: payload.meta.pagination };
}
