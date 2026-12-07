import type { NextRequest } from "next/server";

const apiBaseUrl = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const safeDate = /^\d{4}-\d{2}-\d{2}$/;
const safeTimezone = /^[A-Za-z0-9_+\-/]{1,64}$/;

export async function GET(request: NextRequest) {
  const from = request.nextUrl.searchParams.get("from") ?? "";
  const to = request.nextUrl.searchParams.get("to") ?? "";
  const timezone = request.nextUrl.searchParams.get("timezone") ?? "UTC";
  if ((from && !safeDate.test(from)) || (to && !safeDate.test(to)) || !safeTimezone.test(timezone)) {
    return Response.json({ success: false, error: { code: "validation_failed", message: "Invalid calendar parameters." } }, { status: 422, headers: { "Cache-Control": "no-store" } });
  }
  const query = new URLSearchParams();
  if (from) query.set("from", from);
  if (to) query.set("to", to);
  query.set("timezone", timezone);
  query.set("locale", "fr");
  const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  const cookie = request.headers.get("cookie");
  if (cookie) headers.set("Cookie", cookie);
  try {
    const upstream = await fetch(`${apiBaseUrl}/api/v3/me/calendar?${query}`, { headers, cache: "no-store", signal: AbortSignal.timeout(15_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Calendar is temporarily unavailable." }, meta: { api_version: "v3" } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}
