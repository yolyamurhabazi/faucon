import type { NextRequest } from "next/server";

const apiBaseUrl = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const identifierPattern = /^[A-Za-z0-9-]{1,128}$/;
const uuidPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
interface RouteContext { params: Promise<{ path: string[] }>; }

export async function POST(request: NextRequest, context: RouteContext) { return mutate(request, context, "POST"); }
export async function PATCH(request: NextRequest, context: RouteContext) { return mutate(request, context, "PATCH"); }
export async function DELETE(request: NextRequest, context: RouteContext) { return mutate(request, context, "DELETE"); }

async function mutate(request: NextRequest, context: RouteContext, method: "POST" | "PATCH" | "DELETE") {
  const path = (await context.params).path;
  const couponPreview = method === "POST" && path.length === 2 && path[0] === "coupons" && path[1] === "validate";
  const itemMutation = path.length === 2 && path[0] === "items" && uuidPattern.test(path[1]);
  const valid = method === "POST"
    ? couponPreview || (path.length === 2 && (path[0] === "courses" || path[0] === "products" || path[0] === "bundles" || path[0] === "event-tickets" || path[0] === "meeting-packages") && identifierPattern.test(path[1]))
    : itemMutation;
  if (!valid) return Response.json({ success: false, error: { code: "not_found", message: "Cart route not found." } }, { status: 404 });
  const body = await request.text();
  if (new TextEncoder().encode(body).byteLength > 1024) return Response.json({ success: false, error: { code: "payload_too_large", message: "The request is too large." } }, { status: 413 });
  const key = request.headers.get("idempotency-key") ?? "";
  if (!couponPreview && !uuidPattern.test(key)) return Response.json({ success: false, error: { code: "validation_failed", message: "Idempotency-Key must be a UUID." } }, { status: 422 });
  const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr", "Content-Type": "application/json" });
  if (!couponPreview) headers.set("Idempotency-Key", key);
  const cookie = request.headers.get("cookie"), csrf = request.headers.get("x-csrf-token");
  if (cookie) headers.set("Cookie", cookie);
  if (csrf) headers.set("X-CSRF-Token", csrf);
  const upstreamPath = couponPreview
    ? "/api/v3/cart/coupons/validate"
    : method === "POST"
      ? `/api/v3/cart/${path[0]}/${encodeURIComponent(path[1])}`
      : `/api/v3/cart/items/${encodeURIComponent(path[1])}`;
  try {
    const upstream = await fetch(`${apiBaseUrl}${upstreamPath}?locale=fr`, { method, body: body || "{}", headers, cache: "no-store", signal: AbortSignal.timeout(15_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Cart is temporarily unavailable." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}
