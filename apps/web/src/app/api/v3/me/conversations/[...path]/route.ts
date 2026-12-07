import type { NextRequest } from "next/server";

import { messagingError, proxyMessaging, safeConversationQuery } from "@/lib/messaging-proxy";

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;

type Context = { params: Promise<{ path: string[] }> };

export async function GET(request: NextRequest, context: Context) {
  const { path } = await context.params;
  if (path.length === 1 && path[0] === "unread-count") return proxyMessaging(request, "/api/v3/me/conversations/unread-count", "GET");
  if (path.length === 1 && path[0] === "recipients") return proxyMessaging(request, `/api/v3/me/conversations/recipients${safeConversationQuery(request, "recipients")}`, "GET");
  if (path.length === 1 && uuid.test(path[0])) return proxyMessaging(request, `/api/v3/me/conversations/${path[0]}${safeConversationQuery(request, "conversation")}`, "GET");
  if (path.length === 2 && uuid.test(path[0]) && path[1] === "search") return proxyMessaging(request, `/api/v3/me/conversations/${path[0]}/search${safeConversationQuery(request, "search")}`, "GET");
  return messagingError();
}

export async function POST(request: NextRequest, context: Context) {
  const { path } = await context.params;
  if (path.length === 1 && path[0] === "read-all") return proxyMessaging(request, "/api/v3/me/conversations/read-all", "POST", 1024);
  if (path.length === 2 && uuid.test(path[0]) && path[1] === "read") return proxyMessaging(request, `/api/v3/me/conversations/${path[0]}/read`, "POST", 1024);
  if (path.length === 2 && uuid.test(path[0]) && path[1] === "messages") return proxyMessaging(request, `/api/v3/me/conversations/${path[0]}/messages`, "POST");
  return messagingError();
}

export async function PATCH(request: NextRequest, context: Context) {
  const { path } = await context.params;
  if (path.length === 2 && uuid.test(path[0]) && path[1] === "preferences") return proxyMessaging(request, `/api/v3/me/conversations/${path[0]}/preferences`, "PATCH", 2048);
  return messagingError();
}
