import type { NextRequest } from "next/server";

import { proxyMessaging, safeConversationQuery } from "@/lib/messaging-proxy";

export async function GET(request: NextRequest) {
  return proxyMessaging(request, `/api/v3/me/conversations${safeConversationQuery(request, "workspace")}`, "GET");
}
