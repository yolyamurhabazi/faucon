import type { NextRequest } from "next/server";

import { proxyLegacyMessagingMutation } from "@/lib/legacy-messaging-adapter";
import { messagingError } from "@/lib/messaging-proxy";

const legacyIdentifier = /^[0-9]{1,19}$/;
type Context = { params: Promise<{ recipient: string }> };

export async function POST(request: NextRequest, context: Context) {
  const { recipient } = await context.params;
  if (!legacyIdentifier.test(recipient)) return messagingError();
  return proxyLegacyMessagingMutation(request, `/api/v3/me/messaging/contacts/${encodeURIComponent(`legacy:${recipient}`)}/conversation`, "start");
}
