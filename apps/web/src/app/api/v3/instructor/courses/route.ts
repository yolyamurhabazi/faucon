import type { NextRequest } from "next/server";

const apiBaseUrl = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const statuses = new Set(["", "active", "pending", "is_draft", "inactive"]);
const types = new Set(["", "webinar", "course", "text_lesson"]);
const sorts = new Set(["", "newest", "oldest", "title", "learners_high", "pending_reviews"]);
const safeUUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export async function GET(request: NextRequest) {
  const values = request.nextUrl.searchParams;
  const status = values.get("status") ?? "";
  const type = values.get("type") ?? "";
  const sort = values.get("sort") ?? "newest";
  const search = (values.get("search") ?? "").trim();
  const page = values.get("page") ?? "1";
  if (!statuses.has(status) || !types.has(type) || !sorts.has(sort) || search.length > 255 || !/^[1-9][0-9]{0,5}$/.test(page)) {
    return Response.json({ success: false, error: { code: "validation_failed", message: "Invalid instructor course filters." } }, { status: 422, headers: { "Cache-Control": "no-store" } });
  }
  const query = new URLSearchParams({ status, type, sort, search, page, per_page: "12", locale: "fr" });
  const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  const cookie = request.headers.get("cookie");
  if (cookie) headers.set("Cookie", cookie);
  try {
    const upstream = await fetch(`${apiBaseUrl}/api/v3/instructor/courses?${query}`, { headers, cache: "no-store", signal: AbortSignal.timeout(15_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Instructor courses are temporarily unavailable." }, meta: { api_version: "v3" } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}

export async function POST(request: NextRequest) {
  const key = request.headers.get("idempotency-key") ?? "";
  if (!safeUUID.test(key)) return Response.json({ success: false, error: { code: "idempotency_key_required", message: "A UUID idempotency key is required." } }, { status: 422, headers: { "Cache-Control": "no-store" } });
  return proxyMutation(request, "/api/v3/instructor/courses", "POST", key);
}

async function proxyMutation(request: NextRequest, path: string, method: "POST" | "PATCH", key: string) {
  const maximumBytes = 64 * 1024;
  const declaredLength = Number(request.headers.get("content-length") ?? "0");
  if (Number.isFinite(declaredLength) && declaredLength > maximumBytes) return tooLarge();
  const body = await request.text();
  if (new TextEncoder().encode(body).byteLength > maximumBytes) return tooLarge();
  const headers = new Headers({ Accept: "application/json", "Content-Type": "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr", "Idempotency-Key": key });
  for (const name of ["cookie", "x-csrf-token"]) { const value = request.headers.get(name); if (value) headers.set(name, value); }
  try {
    const upstream = await fetch(`${apiBaseUrl}${path}?locale=fr`, { method, body, headers, cache: "no-store", signal: AbortSignal.timeout(15_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Course authoring is temporarily unavailable." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}

function tooLarge() { return Response.json({ success: false, error: { code: "payload_too_large", message: "The request is too large." } }, { status: 413, headers: { "Cache-Control": "no-store" } }); }
