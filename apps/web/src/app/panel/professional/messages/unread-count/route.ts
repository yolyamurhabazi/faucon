import type { NextRequest } from "next/server";

import { proxyLegacyMessagingRead } from "@/lib/legacy-messaging-adapter";

export async function GET(request: NextRequest) {
  return proxyLegacyMessagingRead(request, "/api/v3/me/conversations/unread-count", "unread");
}
