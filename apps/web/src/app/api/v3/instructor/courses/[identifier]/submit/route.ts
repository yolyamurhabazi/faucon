import type { NextRequest } from "next/server";

const apiBaseUrl = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const safeUUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export async function POST(request: NextRequest, context: { params: Promise<{ identifier: string }> }) {
  const identifier = (await context.params).identifier.trim();
  const key = request.headers.get("idempotency-key") ?? "";
  if (!identifier || identifier.length > 180 || /[\\/\r\n\0]/.test(identifier) || !safeUUID.test(key)) return Response.json({ success: false, error: { code: "validation_failed", message: "The course request is invalid." } }, { status: 422, headers: { "Cache-Control": "no-store" } });
  const headers = new Headers({ Accept: "application/json", "Content-Type": "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr", "Idempotency-Key": key });
  for (const name of ["cookie", "x-csrf-token"]) { const value = request.headers.get(name); if (value) headers.set(name, value); }
  try {
    const upstream = await fetch(`${apiBaseUrl}/api/v3/instructor/courses/${encodeURIComponent(identifier)}/submit?locale=fr`, { method: "POST", body: "{}", headers, cache: "no-store", signal: AbortSignal.timeout(15_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Course submission is temporarily unavailable." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}
