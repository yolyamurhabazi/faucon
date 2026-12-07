import type { NextRequest } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const uuidPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export async function POST(request: NextRequest, context: { params: Promise<{ identifier: string }> }) {
  const { identifier } = await context.params;
  const key = request.headers.get("idempotency-key") ?? "";
  if (!uuidPattern.test(identifier) || !uuidPattern.test(key)) {
    return Response.json({ success: false, error: { code: "validation_failed", message: "The meeting package request is invalid." } }, { status: 422 });
  }
  const body = await request.text();
  if (new TextEncoder().encode(body).byteLength > 1024) {
    return Response.json({ success: false, error: { code: "payload_too_large", message: "The request is too large." } }, { status: 413 });
  }
  const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr", "Content-Type": "application/json", "Idempotency-Key": key });
  const cookie = request.headers.get("cookie");
  const csrf = request.headers.get("x-csrf-token");
  if (cookie) headers.set("Cookie", cookie);
  if (csrf) headers.set("X-CSRF-Token", csrf);
  try {
    const upstream = await fetch(`${apiBaseURL}/api/v3/meeting-packages/${identifier}/acquire?locale=fr`, { method: "POST", body: body || "{}", headers, cache: "no-store", signal: AbortSignal.timeout(15_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Meeting packages are temporarily unavailable." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}
