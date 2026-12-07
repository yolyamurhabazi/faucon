import type { NextRequest } from "next/server";

const apiBaseUrl = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const safeUUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
interface RouteContext { params: Promise<{ identifier: string }>; }

export async function GET(request: NextRequest, context: RouteContext) {
  const identifier = await safeIdentifier(context);
  if (!identifier) return invalid();
  return proxy(request, "GET", `/api/v3/instructor/courses/${encodeURIComponent(identifier)}/editor?locale=fr`);
}

export async function PATCH(request: NextRequest, context: RouteContext) {
  const identifier = await safeIdentifier(context);
  const key = request.headers.get("idempotency-key") ?? "";
  if (!identifier || !safeUUID.test(key)) return invalid();
  return proxy(request, "PATCH", `/api/v3/instructor/courses/${encodeURIComponent(identifier)}/editor?locale=fr`, key);
}

async function proxy(request: NextRequest, method: "GET" | "PATCH", path: string, key = "") {
  const maximumBytes = 64 * 1024;
  const body = method === "PATCH" ? await request.text() : "";
  if (body && new TextEncoder().encode(body).byteLength > maximumBytes) return Response.json({ success: false, error: { code: "payload_too_large", message: "The request is too large." } }, { status: 413 });
  const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  for (const name of ["cookie", "x-csrf-token"]) { const value = request.headers.get(name); if (value) headers.set(name, value); }
  if (key) headers.set("Idempotency-Key", key);
  if (body) headers.set("Content-Type", "application/json");
  try {
    const upstream = await fetch(`${apiBaseUrl}${path}`, { method, body: body || undefined, headers, cache: "no-store", signal: AbortSignal.timeout(15_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Course authoring is temporarily unavailable." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}

async function safeIdentifier(context: RouteContext) { const value = (await context.params).identifier.trim(); return value && value.length <= 180 && !/[\\/\r\n\0]/.test(value) ? value : ""; }
function invalid() { return Response.json({ success: false, error: { code: "validation_failed", message: "The course request is invalid." } }, { status: 422, headers: { "Cache-Control": "no-store" } }); }
