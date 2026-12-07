import type { NextRequest } from "next/server";

import { messagingError, proxyMessaging } from "@/lib/messaging-proxy";

const recipient = /^[a-zA-Z0-9._@-]{1,120}$/;
type Context = { params: Promise<{ path: string[] }> };

export async function POST(request: NextRequest, context: Context) {
  const { path } = await context.params;
  if (path.length === 3 && path[0] === "contacts" && recipient.test(path[1]) && path[2] === "conversation") {
    return proxyMessaging(request, `/api/v3/me/messaging/contacts/${encodeURIComponent(path[1])}/conversation`, "POST", 1024);
  }
  return messagingError();
}
