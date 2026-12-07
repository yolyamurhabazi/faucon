import type { NextRequest } from "next/server";

import { proxyForum } from "@/lib/forum-proxy";

export async function GET(request: NextRequest) {
  return proxyForum(request, "", "GET");
}
