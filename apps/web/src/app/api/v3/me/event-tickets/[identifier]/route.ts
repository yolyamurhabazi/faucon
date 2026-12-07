import type { NextRequest } from "next/server";
import { eventPassProxyError, proxyEventPass } from "@/lib/event-pass-proxy";

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;

export async function GET(request: NextRequest, { params }: { params: Promise<{ identifier: string }> }) {
  const { identifier } = await params;
  if (!uuid.test(identifier)) return eventPassProxyError("event_ticket_not_found", "Billet introuvable.", 404);
  return proxyEventPass(request, `/api/v3/me/event-tickets/${identifier}?locale=fr`, "GET");
}
