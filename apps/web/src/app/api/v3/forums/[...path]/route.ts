import type { NextRequest } from "next/server";

import { proxyForum } from "@/lib/forum-proxy";

type Context = { params: Promise<{ path: string[] }> };

export async function GET(request: NextRequest, context: Context) {
  return proxyForum(request, (await context.params).path.join("/"), "GET");
}

export async function POST(request: NextRequest, context: Context) {
  return proxyForum(request, (await context.params).path.join("/"), "POST");
}
