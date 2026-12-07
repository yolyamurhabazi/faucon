import type { NextRequest } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const identifier = "[A-Za-z0-9][A-Za-z0-9_-]{0,159}";
const allowedPath = new RegExp(`^(?:|categories|${identifier}|${identifier}/reports)$`, "i");

export async function proxyEvent(request: NextRequest, path: string, method: "GET" | "POST") {
  if (!allowedPath.test(path)) return Response.json({ success: false, error: { code: "route_not_found", message: "Event route not found." } }, { status: 404 });
  let body: ArrayBuffer | undefined;
  if (method === "POST") {
    body = await request.arrayBuffer();
    if (body.byteLength > 12 * 1024) return Response.json({ success: false, error: { code: "payload_too_large", message: "La requête est trop volumineuse." } }, { status: 413 });
  }
  const outgoing = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  for (const name of ["cookie", "x-csrf-token", "idempotency-key"]) { const value = request.headers.get(name); if (value) outgoing.set(name, value); }
  if (method === "POST") outgoing.set("Content-Type", request.headers.get("content-type") ?? "application/json");
  try {
    const upstreamPath = path ? `/api/v3/events/${path}` : "/api/v3/events";
    const upstream = await fetch(`${apiBaseURL}${upstreamPath}${method === "GET" ? request.nextUrl.search : ""}`, { method, body, headers: outgoing, cache: "no-store", signal: AbortSignal.timeout(15_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8", "Cache-Control": "private, no-store", "X-Content-Type-Options": "nosniff" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Les événements sont temporairement indisponibles." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}
