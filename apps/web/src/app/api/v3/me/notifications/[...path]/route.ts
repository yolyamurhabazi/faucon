import type { NextRequest } from "next/server";

import { notificationProxyError, proxyNotifications } from "@/lib/notification-proxy";

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;
type Context = { params: Promise<{ path: string[] }> };

export async function GET(request: NextRequest, context: Context) {
  const { path } = await context.params;
  if (path.length === 1 && path[0] === "unread-count") {
    return proxyNotifications(request, "/api/v3/me/notifications/unread-count", "GET");
  }
  return notificationProxyError();
}

export async function POST(request: NextRequest, context: Context) {
  const { path } = await context.params;
  if (path.length === 1 && path[0] === "read-all") {
    return proxyNotifications(request, "/api/v3/me/notifications/read-all", "POST");
  }
  if (path.length === 2 && uuid.test(path[0]) && ["read", "dismiss"].includes(path[1])) {
    return proxyNotifications(request, `/api/v3/me/notifications/${path[0]}/${path[1]}`, "POST");
  }
  return notificationProxyError();
}
