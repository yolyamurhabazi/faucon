import type { NextRequest } from "next/server";

import { proxyMeetingPackageSession } from "@/lib/meeting-packages-proxy";

export const dynamic = "force-dynamic";
type Context = { params: Promise<{ view: string; sale: string }> };

export async function GET(request: NextRequest, context: Context) {
  const { view, sale } = await context.params;
  return proxyMeetingPackageSession(request, view, sale);
}
