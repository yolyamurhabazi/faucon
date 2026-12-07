import type { NextRequest } from "next/server";

import { proxyLegacyMessagingRead } from "@/lib/legacy-messaging-adapter";
import { messagingError, safeConversationQuery } from "@/lib/messaging-proxy";

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;
type Context = { params: Promise<{ publicId: string }> };

export async function GET(request: NextRequest, context: Context) {
  const { publicId } = await context.params;
  if (!uuid.test(publicId)) return messagingError();
  return proxyLegacyMessagingRead(request, `/api/v3/me/conversations/${publicId}${safeConversationQuery(request, "conversation")}`, "conversation");
}
