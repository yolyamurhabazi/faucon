import type { NextRequest } from "next/server";

import { proxyLegacyMessagingMutation } from "@/lib/legacy-messaging-adapter";
import { messagingError } from "@/lib/messaging-proxy";

const recipient = /^[a-zA-Z0-9._@-]{1,120}$/;
type Context = { params: Promise<{ username: string }> };

export async function POST(request: NextRequest, context: Context) {
  const { username } = await context.params;
  if (!recipient.test(username)) return messagingError();
  return proxyLegacyMessagingMutation(request, `/api/v3/me/messaging/contacts/${encodeURIComponent(username)}/conversation`, "start");
}
