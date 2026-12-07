import type { NextRequest } from "next/server";

import { proxyMeetingSettings } from "@/lib/meeting-settings-proxy";

export const dynamic = "force-dynamic";
export async function DELETE(request: NextRequest, context: { params: Promise<{ identifier: string }> }) {
  const { identifier } = await context.params;
  return proxyMeetingSettings(request, `/slots/${encodeURIComponent(identifier)}`);
}
