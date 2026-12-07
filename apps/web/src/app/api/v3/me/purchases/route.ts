import type { NextRequest } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const statuses = new Set(["", "active", "refunded"]);

export async function GET(request: NextRequest) {
  const status = request.nextUrl.searchParams.get("status") ?? "";
  const page = request.nextUrl.searchParams.get("page") ?? "1";
  if (!statuses.has(status) || !/^[1-9][0-9]{0,5}$/.test(page)) return Response.json({ success: false, error: { code: "validation_failed", message: "Invalid purchase history filters." } }, { status: 422, headers: { "Cache-Control": "no-store" } });
  const outgoing = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  const cookie = request.headers.get("cookie");
  if (cookie) outgoing.set("cookie", cookie);
  const query = new URLSearchParams({ status, page, locale: "fr" });
  try {
    const upstream = await fetch(`${apiBaseURL}/api/v3/me/purchases?${query}`, { headers: outgoing, cache: "no-store", signal: AbortSignal.timeout(10_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "L’historique des achats est temporairement indisponible." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}
