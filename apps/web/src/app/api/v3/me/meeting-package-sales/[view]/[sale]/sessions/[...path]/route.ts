import type { NextRequest } from "next/server";

import { proxyMeetingPackageSession } from "@/lib/meeting-packages-proxy";

export const dynamic = "force-dynamic";
type Context = { params: Promise<{ view: string; sale: string; path: string[] }> };

async function forward(request: NextRequest, context: Context) {
  const { view, sale, path } = await context.params;
  return proxyMeetingPackageSession(request, view, sale, path.join("/"));
}

export const GET = forward;
export const PATCH = forward;
export const PUT = forward;
export const POST = forward;
