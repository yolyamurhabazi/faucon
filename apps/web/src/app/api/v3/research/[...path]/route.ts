import type { NextRequest } from "next/server";

import { proxyResearchInteraction } from "@/lib/research-interaction-proxy";

type Context = { params: Promise<{ path: string[] }> };

export async function POST(request: NextRequest, context: Context) {
  const { path } = await context.params;
  return proxyResearchInteraction(request, path.join("/"));
}
