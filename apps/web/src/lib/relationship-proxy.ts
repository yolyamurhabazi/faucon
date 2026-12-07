import type { NextRequest } from "next/server";

const api = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function proxyRelationship(request: NextRequest, path: string, method: "GET" | "POST" | "DELETE", maximumBytes = 8 * 1024) {
  let body: string | undefined;
  if (method !== "GET") {
    body = await request.text();
    if (new TextEncoder().encode(body).byteLength > maximumBytes) return Response.json({ success: false, error: { code: "payload_too_large", message: "La requête est trop volumineuse." } }, { status: 413 });
  }
  const outgoing = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  for (const name of ["cookie", "x-csrf-token", "idempotency-key"]) {
    const value = request.headers.get(name);
    if (value) outgoing.set(name, value);
  }
  if (method !== "GET" && body) outgoing.set("Content-Type", "application/json");
  try {
    const upstream = await fetch(`${api}${path}`, { method, body: body || undefined, headers: outgoing, cache: "no-store", signal: AbortSignal.timeout(15_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Le réseau professionnel est temporairement indisponible." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}

export function relationshipProxyError() {
  return Response.json({ success: false, error: { code: "route_not_found", message: "Route Réseau introuvable." } }, { status: 404, headers: { "Cache-Control": "no-store" } });
}
