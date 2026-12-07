import type { NextRequest } from "next/server";
import { eventPassProxyError, proxyEventPass } from "@/lib/event-pass-proxy";

const statuses = new Set(["", "active", "refunded", "cancelled"]);

export async function GET(request: NextRequest) {
  const status = request.nextUrl.searchParams.get("status")?.trim() ?? "";
  const page = request.nextUrl.searchParams.get("page")?.trim() ?? "1";
  if (!statuses.has(status) || !/^[1-9][0-9]{0,5}$/.test(page)) return eventPassProxyError("validation_failed", "Les filtres de billets sont invalides.", 422);
  return proxyEventPass(request, `/api/v3/me/event-tickets?${new URLSearchParams({ status, page, locale: "fr" })}`, "GET");
}
