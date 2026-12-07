import type { NextRequest } from "next/server";

import { proxyLegacyMessagingRead } from "@/lib/legacy-messaging-adapter";
import { safeConversationQuery } from "@/lib/messaging-proxy";

export async function GET(request: NextRequest) {
  return proxyLegacyMessagingRead(request, `/api/v3/me/conversations/recipients${safeConversationQuery(request, "recipients")}`, "recipients");
}
