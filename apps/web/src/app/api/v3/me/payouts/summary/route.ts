import type { NextRequest } from "next/server";

const apiBaseUrl = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function GET(request: NextRequest) {
  const currency = (request.nextUrl.searchParams.get("currency") ?? "").toUpperCase();
  if (!/^[A-Z]{3}$/.test(currency)) return Response.json({ success: false, error: { code: "validation_failed", message: "Invalid payout currency." } }, { status: 422, headers: { "Cache-Control": "no-store" } });
  const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  const cookie = request.headers.get("cookie");
  if (cookie) headers.set("Cookie", cookie);
  try {
    const upstream = await fetch(`${apiBaseUrl}/api/v3/me/payouts/summary?${new URLSearchParams({ currency })}`, { headers, cache: "no-store", signal: AbortSignal.timeout(15_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Payout service is temporarily unavailable." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}
