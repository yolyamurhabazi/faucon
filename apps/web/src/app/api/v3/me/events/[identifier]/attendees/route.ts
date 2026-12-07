import type { NextRequest } from "next/server";
import { eventPassProxyError, proxyEventPass } from "@/lib/event-pass-proxy";

const identifierPattern = /^[A-Za-z0-9-]{1,128}$/;
const statuses = new Set(["", "pending", "checked_in", "active", "refunded", "cancelled"]);

export async function GET(request: NextRequest, { params }: { params: Promise<{ identifier: string }> }) {
  const { identifier } = await params;
  const status = request.nextUrl.searchParams.get("status")?.trim() ?? "";
  const search = request.nextUrl.searchParams.get("search")?.trim() ?? "";
  const page = request.nextUrl.searchParams.get("page")?.trim() ?? "1";
  if (!identifierPattern.test(identifier) || !statuses.has(status) || search.length > 160 || !/^[1-9][0-9]{0,5}$/.test(page)) return eventPassProxyError("validation_failed", "Les filtres de participants sont invalides.", 422);
  const query = new URLSearchParams({ status, search, page, locale: "fr" });
  return proxyEventPass(request, `/api/v3/me/events/${encodeURIComponent(identifier)}/attendees?${query}`, "GET");
}
