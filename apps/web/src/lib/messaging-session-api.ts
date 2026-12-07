import "server-only";

import { cookies, headers } from "next/headers";

import type { MessagingEnvelope, MessagingWorkspaceData } from "@/lib/messaging-types";

export class MessagingSessionError extends Error {
  constructor(public readonly status: number, message: string) {
    super(message);
  }
}

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function getMessagingWorkspace(activeConversation?: string): Promise<MessagingWorkspaceData> {
  const query = new URLSearchParams({ limit: "40" });
  if (activeConversation) query.set("active", activeConversation);
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const response = await fetch(`${apiBaseURL}/api/v3/me/conversations?${query}`, {
    headers: {
      Accept: "application/json",
      Cookie: cookieStore.toString(),
      "Accept-Language": requestHeaders.get("accept-language") ?? "fr",
    },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as MessagingEnvelope<MessagingWorkspaceData>;
  if (!response.ok || !payload.success || !payload.data) {
    throw new MessagingSessionError(response.status, payload.error?.message ?? "Messagerie temporairement indisponible");
  }
  return payload.data;
}
