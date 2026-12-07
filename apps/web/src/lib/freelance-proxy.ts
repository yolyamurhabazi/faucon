import type { NextRequest } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function proxyFreelance(request: NextRequest, upstreamPath: string, method: "GET" | "POST", maximumBytes = 48 * 1024) {
  let body: ArrayBuffer | undefined;
  if (method === "POST") {
    body = await request.arrayBuffer();
    if (body.byteLength > maximumBytes) return Response.json({ success: false, error: { code: "payload_too_large", message: "The request is too large." } }, { status: 413 });
  }
  const outgoing = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  for (const name of ["cookie", "x-csrf-token", "idempotency-key"]) {
    const value = request.headers.get(name);
    if (value) outgoing.set(name, value);
  }
  if (method === "POST") outgoing.set("Content-Type", "application/json");
  try {
    const upstream = await fetch(`${apiBaseURL}${upstreamPath}`, { method, body, headers: outgoing, cache: "no-store", signal: AbortSignal.timeout(15_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "L’espace freelance est temporairement indisponible." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}

export function freelanceRouteError() {
  return Response.json({ success: false, error: { code: "route_not_found", message: "Freelance route not found." } }, { status: 404 });
}
