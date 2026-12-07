import type { NextRequest } from "next/server";

import { proxySocial } from "@/lib/social-proxy";

type Context = { params: Promise<{ path: string[] }> };

export async function GET(request: NextRequest, context: Context) {
  const { path } = await context.params;
  return proxySocial(request, path.join("/"), "GET");
}

export async function POST(request: NextRequest, context: Context) {
  const { path } = await context.params;
  return proxySocial(request, path.join("/"), "POST");
}
