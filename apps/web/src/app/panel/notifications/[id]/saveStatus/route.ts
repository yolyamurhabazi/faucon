import type { NextRequest } from "next/server";

import { proxyLegacyNotificationMutation } from "@/lib/legacy-notification-adapter";
import { notificationProxyError } from "@/lib/notification-proxy";

const legacyIdentifier = /^[0-9]{1,19}$/;
type Context = { params: Promise<{ id: string }> };

export async function GET(request: NextRequest, context: Context) {
  const { id } = await context.params;
  if (!legacyIdentifier.test(id)) return notificationProxyError();
  return proxyLegacyNotificationMutation(
    request,
    `/api/v3/me/notifications/${encodeURIComponent(`legacy:${id}`)}/read`,
    "read",
  );
}
