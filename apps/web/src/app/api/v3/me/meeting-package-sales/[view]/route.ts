import type { NextRequest } from "next/server";

import { proxyMeetingPackageSales } from "@/lib/meeting-packages-proxy";

export const dynamic = "force-dynamic";
type Context = { params: Promise<{ view: string }> };
export async function GET(request: NextRequest, context: Context) { const { view } = await context.params; return proxyMeetingPackageSales(request, view); }
