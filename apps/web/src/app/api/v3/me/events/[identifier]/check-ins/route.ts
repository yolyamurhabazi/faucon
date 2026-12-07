import type { NextRequest } from "next/server";
import { eventPassProxyError, proxyEventPass } from "@/lib/event-pass-proxy";

const identifierPattern = /^[A-Za-z0-9-]{1,128}$/;

export async function POST(request: NextRequest, { params }: { params: Promise<{ identifier: string }> }) {
  const { identifier } = await params;
  if (!identifierPattern.test(identifier)) return eventPassProxyError("event_not_found", "Événement introuvable.", 404);
  return proxyEventPass(request, `/api/v3/me/events/${encodeURIComponent(identifier)}/check-ins`, "POST");
}
