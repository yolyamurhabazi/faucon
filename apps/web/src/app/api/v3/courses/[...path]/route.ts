import type { NextRequest } from "next/server";

const apiBaseUrl = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const safeIdentifier = /^[A-Za-z0-9-]{1,128}$/;
const safeUUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
interface RouteContext { params: Promise<{ path: string[] }>; }

export async function POST(request: NextRequest, context: RouteContext) {
  const path = (await context.params).path;
  if (path.length !== 2 || !safeIdentifier.test(path[0]) || path[1] !== "enroll-free") return notFound();
  const length = Number(request.headers.get("content-length") ?? "0");
  if (Number.isFinite(length) && length > 1024) return Response.json({ success: false, error: { code: "payload_too_large", message: "The request is too large." } }, { status: 413 });
  const body = await request.text();
  if (new TextEncoder().encode(body).byteLength > 1024) return Response.json({ success: false, error: { code: "payload_too_large", message: "The request is too large." } }, { status: 413 });
  const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr", "Content-Type": "application/json" });
  const cookie = request.headers.get("cookie"), csrf = request.headers.get("x-csrf-token"), key = request.headers.get("idempotency-key");
  if (cookie) headers.set("Cookie", cookie);
  if (csrf) headers.set("X-CSRF-Token", csrf);
  if (key && safeUUID.test(key)) headers.set("Idempotency-Key", key);
  try {
    const upstream = await fetch(`${apiBaseUrl}/api/v3/courses/${encodeURIComponent(path[0])}/enroll-free`, { method: "POST", body: body || "{}", headers, cache: "no-store", signal: AbortSignal.timeout(15_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Free enrollment is temporarily unavailable." }, meta: { api_version: "v3" } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}

function notFound() { return Response.json({ success: false, error: { code: "not_found", message: "Course route not found." } }, { status: 404, headers: { "Cache-Control": "no-store" } }); }
