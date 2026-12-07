import type { NextRequest } from "next/server";

import { proxyMeetingBookingAction } from "@/lib/meeting-bookings-proxy";
import type { MeetingBookingView } from "@/lib/meeting-bookings-types";

export const dynamic = "force-dynamic";
type Context = { params: Promise<{ view: string; identifier: string }> };

function normalize(view: string): MeetingBookingView | null {
  return view === "reservations" || view === "requests" ? view : null;
}

export async function GET(request: NextRequest, context: Context) {
  const { view: rawView, identifier } = await context.params;
  const view = normalize(rawView);
  if (!view) return Response.json({ success: false, error: { code: "not_found", message: "Ressource introuvable." } }, { status: 404 });
  return proxyMeetingBookingAction(request, view, identifier, "access");
}

export async function PUT(request: NextRequest, context: Context) {
  const { view: rawView, identifier } = await context.params;
  const view = normalize(rawView);
  if (view !== "requests") return Response.json({ success: false, error: { code: "not_found", message: "Ressource introuvable." } }, { status: 404 });
  return proxyMeetingBookingAction(request, view, identifier, "access");
}
