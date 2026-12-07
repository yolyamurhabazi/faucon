import type { NextRequest } from "next/server";

import { proxyMeetingPackages } from "@/lib/meeting-packages-proxy";

export const dynamic = "force-dynamic";
type Context = { params: Promise<{ identifier: string }> };
export async function PATCH(request: NextRequest, context: Context) { const { identifier } = await context.params; return proxyMeetingPackages(request, `/${encodeURIComponent(identifier)}`); }
export async function DELETE(request: NextRequest, context: Context) { const { identifier } = await context.params; return proxyMeetingPackages(request, `/${encodeURIComponent(identifier)}`); }
