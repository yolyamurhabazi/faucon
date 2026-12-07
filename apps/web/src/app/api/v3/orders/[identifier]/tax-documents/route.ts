import type { NextRequest } from "next/server";

const apiBaseUrl = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const orderIdentifierPattern = /^(?:[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}|FT-[A-F0-9]{12})$/i;
interface RouteContext { params: Promise<{ identifier: string }>; }

export async function GET(request: NextRequest, context: RouteContext) {
  const identifier = (await context.params).identifier;
  if (!orderIdentifierPattern.test(identifier)) {
    return Response.json({ success: false, error: { code: "validation_failed", message: "The order identifier is invalid." } }, { status: 422, headers: { "Cache-Control": "no-store" } });
  }
  const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  const cookie = request.headers.get("cookie");
  if (cookie) headers.set("Cookie", cookie);
  try {
    const upstream = await fetch(`${apiBaseUrl}/api/v3/me/orders/${encodeURIComponent(identifier)}/tax-documents`, { headers, cache: "no-store", signal: AbortSignal.timeout(15_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Transaction receipts are temporarily unavailable." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}
