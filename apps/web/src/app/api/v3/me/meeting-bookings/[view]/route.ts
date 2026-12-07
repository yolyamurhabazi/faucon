import type { NextRequest } from "next/server";

import { proxyMeetingBookings } from "@/lib/meeting-bookings-proxy";

interface Context { params: Promise<{ view: string }> }

export async function GET(request: NextRequest, context: Context) {
  const view = (await context.params).view;
  if (view !== "reservations" && view !== "requests") return Response.json({ success: false, error: { code: "route_not_found", message: "Route de rendez-vous introuvable." } }, { status: 404 });
  return proxyMeetingBookings(request, view);
}
