import type { NextRequest } from "next/server";

const apiBaseUrl = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const safeIdentifier = /^[a-zA-Z0-9-]{1,128}$/;
// Migrated Laravel identifiers are deterministic PostgreSQL UUIDs and do not
// all encode an RFC version nibble. Keep the canonical shape allowlist while
// accepting every value PostgreSQL stores in the uuid type.
const safeUUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

interface RouteContext { params: Promise<{ path: string[] }>; }

export async function GET(request: NextRequest, context: RouteContext) {
  const path = (await context.params).path;
  if (path.length === 2 && path[0] === "me" && path[1] === "courses") return proxy(request, "GET", "/api/v3/me/courses");
  if (path.length === 2 && path[0] === "course" && safeIdentifier.test(path[1])) return proxy(request, "GET", `/api/v3/learning/${encodeURIComponent(path[1])}`);
  if (path.length === 4 && path[0] === "course" && safeIdentifier.test(path[1]) && path[2] === "quizzes" && safeUUID.test(path[3])) return proxy(request, "GET", `/api/v3/learning/${encodeURIComponent(path[1])}/quizzes/${path[3]}`);
  if (path.length === 4 && path[0] === "course" && safeIdentifier.test(path[1]) && path[2] === "assignments" && safeUUID.test(path[3])) return proxy(request, "GET", `/api/v3/learning/${encodeURIComponent(path[1])}/assignments/${path[3]}`);
  if (path.length === 4 && path[0] === "course" && safeIdentifier.test(path[1]) && path[2] === "sessions" && safeUUID.test(path[3])) return proxy(request, "GET", `/api/v3/learning/${encodeURIComponent(path[1])}/sessions/${path[3]}`);
  if (path.length === 5 && path[0] === "course" && safeIdentifier.test(path[1]) && path[2] === "items" && safeUUID.test(path[3]) && path[4] === "note") return proxy(request, "GET", `/api/v3/learning/${encodeURIComponent(path[1])}/items/${path[3]}/note`);
  if (path.length === 5 && path[0] === "course" && safeIdentifier.test(path[1]) && path[2] === "files" && safeUUID.test(path[3]) && path[4] === "download") return proxyDownload(request, `/api/v3/learning/${encodeURIComponent(path[1])}/files/${path[3]}/download`);
  if (path.length === 5 && path[0] === "course" && safeIdentifier.test(path[1]) && path[2] === "notes" && safeUUID.test(path[3]) && path[4] === "attachment") return proxyDownload(request, `/api/v3/learning/${encodeURIComponent(path[1])}/notes/${path[3]}/attachment`);
  if (path.length === 6 && path[0] === "course" && safeIdentifier.test(path[1]) && path[2] === "quizzes" && safeUUID.test(path[3]) && path[4] === "attempts" && safeUUID.test(path[5])) return proxy(request, "GET", `/api/v3/learning/${encodeURIComponent(path[1])}/quizzes/${path[3]}/attempts/${path[5]}`);
  return notFound();
}

async function proxyDownload(request: NextRequest, upstreamPath: string) {
  const headers = new Headers({ Accept: "application/octet-stream" });
  const cookie = request.headers.get("cookie");
  const range = request.headers.get("range");
  if (cookie) headers.set("Cookie", cookie);
  if (range) headers.set("Range", range);
  try {
    const upstream = await fetch(`${apiBaseUrl}${upstreamPath}`, { headers, cache: "no-store", redirect: "manual", signal: AbortSignal.timeout(30_000) });
    const responseHeaders = new Headers({ "Cache-Control": "private, no-store", "X-Content-Type-Options": "nosniff" });
    for (const name of ["content-type", "content-length", "content-disposition", "content-range", "accept-ranges", "location"]) {
      const value = upstream.headers.get(name);
      if (value) responseHeaders.set(name, value);
    }
    return new Response(upstream.status >= 300 && upstream.status < 400 ? null : upstream.body, { status: upstream.status, headers: responseHeaders });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Course file delivery is temporarily unavailable." }, meta: { api_version: "v3" } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}

export async function POST(request: NextRequest, context: RouteContext) {
  const path = (await context.params).path;
  if (path.length === 5 && path[0] === "course" && safeIdentifier.test(path[1]) && path[2] === "quizzes" && safeUUID.test(path[3]) && path[4] === "attempts") {
    return proxy(request, "POST", `/api/v3/learning/${encodeURIComponent(path[1])}/quizzes/${path[3]}/attempts`, 8_192);
  }
  if (path.length === 7 && path[0] === "course" && safeIdentifier.test(path[1]) && path[2] === "quizzes" && safeUUID.test(path[3]) && path[4] === "attempts" && safeUUID.test(path[5]) && path[6] === "submit") {
    return proxy(request, "POST", `/api/v3/learning/${encodeURIComponent(path[1])}/quizzes/${path[3]}/attempts/${path[5]}/submit`, 256 * 1024);
  }
  if (path.length === 5 && path[0] === "course" && safeIdentifier.test(path[1]) && path[2] === "assignments" && safeUUID.test(path[3]) && path[4] === "submissions") {
    return proxy(request, "POST", `/api/v3/learning/${encodeURIComponent(path[1])}/assignments/${path[3]}/submissions`, 26 * 1024 * 1024);
  }
  if (path.length === 5 && path[0] === "course" && safeIdentifier.test(path[1]) && path[2] === "sessions" && safeUUID.test(path[3]) && path[4] === "join") {
    return proxy(request, "POST", `/api/v3/learning/${encodeURIComponent(path[1])}/sessions/${path[3]}/join`, 1_024);
  }
  return notFound();
}

export async function PUT(request: NextRequest, context: RouteContext) {
  const path = (await context.params).path;
  if (path.length === 5 && path[0] === "course" && safeIdentifier.test(path[1]) && path[2] === "items" && safeUUID.test(path[3]) && path[4] === "completion") {
    return proxy(request, "PUT", `/api/v3/learning/${encodeURIComponent(path[1])}/items/${path[3]}/completion`, 8_192);
  }
  if (path.length === 5 && path[0] === "course" && safeIdentifier.test(path[1]) && path[2] === "items" && safeUUID.test(path[3]) && path[4] === "note") {
    return proxy(request, "PUT", `/api/v3/learning/${encodeURIComponent(path[1])}/items/${path[3]}/note`, 26 * 1024 * 1024);
  }
  return notFound();
}

export async function DELETE(request: NextRequest, context: RouteContext) {
  const path = (await context.params).path;
  if (path.length === 5 && path[0] === "course" && safeIdentifier.test(path[1]) && path[2] === "items" && safeUUID.test(path[3]) && path[4] === "note") {
    return proxy(request, "DELETE", `/api/v3/learning/${encodeURIComponent(path[1])}/items/${path[3]}/note`);
  }
  return notFound();
}

async function proxy(request: NextRequest, method: "GET" | "POST" | "PUT" | "DELETE", upstreamPath: string, maximumBytes = 8_192) {
  const length = Number(request.headers.get("content-length") ?? "0");
  if (Number.isFinite(length) && length > maximumBytes) return Response.json({ success: false, error: { code: "payload_too_large", message: "The request is too large." }, meta: { api_version: "v3" } }, { status: 413 });
  const rawBody = method === "GET" || method === "DELETE" ? undefined : await request.arrayBuffer();
  if (rawBody && rawBody.byteLength > maximumBytes) return Response.json({ success: false, error: { code: "payload_too_large", message: "The request is too large." }, meta: { api_version: "v3" } }, { status: 413 });
  const body = rawBody?.byteLength ? rawBody : undefined;
  const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  const cookie = request.headers.get("cookie");
  const csrf = request.headers.get("x-csrf-token");
  const idempotencyKey = request.headers.get("idempotency-key");
  if (cookie) headers.set("Cookie", cookie);
  if (csrf) headers.set("X-CSRF-Token", csrf);
  if (idempotencyKey && safeUUID.test(idempotencyKey)) headers.set("Idempotency-Key", idempotencyKey);
  if (body) {
    const contentType = request.headers.get("content-type") ?? "application/json";
    if (contentType === "application/json" || contentType.startsWith("multipart/form-data; boundary=")) headers.set("Content-Type", contentType);
    else return Response.json({ success: false, error: { code: "unsupported_media_type", message: "The request content type is not supported." } }, { status: 415 });
  }
  try {
    const upstream = await fetch(`${apiBaseUrl}${upstreamPath}`, { method, body, headers, cache: "no-store", signal: AbortSignal.timeout(maximumBytes > 1024 * 1024 ? 120_000 : 15_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Learning is temporarily unavailable." }, meta: { api_version: "v3" } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}

function notFound() { return Response.json({ success: false, error: { code: "not_found", message: "Learning route not found." }, meta: { api_version: "v3" } }, { status: 404, headers: { "Cache-Control": "no-store" } }); }
