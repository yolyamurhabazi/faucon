import type { NextRequest } from "next/server";

import { proxyLegacyNotificationMutation } from "@/lib/legacy-notification-adapter";

export async function GET(request: NextRequest) {
  return proxyLegacyNotificationMutation(request, "/api/v3/me/notifications/read-all", "readAll");
}
