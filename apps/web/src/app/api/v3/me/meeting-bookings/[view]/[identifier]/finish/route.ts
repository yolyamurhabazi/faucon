import type { NextRequest } from "next/server";

import { proxyMeetingBookingAction } from "@/lib/meeting-bookings-proxy";

export const dynamic = "force-dynamic";

export async function POST(request: NextRequest, context: { params: Promise<{ view: string; identifier: string }> }) {
  const { view: rawView, identifier } = await context.params;
  if (rawView !== "reservations" && rawView !== "requests") return Response.json({ success: false, error: { code: "not_found", message: "Ressource introuvable." } }, { status: 404 });
  return proxyMeetingBookingAction(request, rawView, identifier, "finish");
}
