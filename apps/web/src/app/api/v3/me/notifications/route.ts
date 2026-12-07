import type { NextRequest } from "next/server";

import { proxyNotifications, safeNotificationQuery } from "@/lib/notification-proxy";

export async function GET(request: NextRequest) {
  return proxyNotifications(request, `/api/v3/me/notifications${safeNotificationQuery(request)}`, "GET");
}
