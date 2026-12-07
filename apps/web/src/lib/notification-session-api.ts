import "server-only";

import { cookies, headers } from "next/headers";

import type { AccountNotification, NotificationEnvelope, NotificationPage } from "@/lib/notification-types";

export class NotificationSessionError extends Error {
  constructor(public readonly status: number, message: string) {
    super(message);
  }
}

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function getAccountNotifications(status = "all", page = 1): Promise<NotificationPage> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const query = new URLSearchParams({ status, page: String(page), per_page: "12" });
  const response = await fetch(`${apiBaseURL}/api/v3/me/notifications?${query}`, {
    headers: {
      Accept: "application/json",
      Cookie: cookieStore.toString(),
      "Accept-Language": requestHeaders.get("accept-language") ?? "fr",
    },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as NotificationEnvelope<AccountNotification[]>;
  if (!response.ok || !payload.success || !payload.data || !payload.meta?.pagination) {
    throw new NotificationSessionError(response.status, payload.error?.message ?? "Notifications temporairement indisponibles");
  }
  return {
    items: payload.data,
    pagination: payload.meta.pagination,
    unread: Math.max(0, payload.meta.unread ?? 0),
  };
}
