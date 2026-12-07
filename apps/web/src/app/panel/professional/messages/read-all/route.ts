import type { NextRequest } from "next/server";

import { proxyLegacyMessagingMutation } from "@/lib/legacy-messaging-adapter";

export async function POST(request: NextRequest) {
  return proxyLegacyMessagingMutation(request, "/api/v3/me/conversations/read-all", "readAll");
}
