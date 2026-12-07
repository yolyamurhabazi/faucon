import type { NextRequest } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function proxyEventPass(request: NextRequest, upstreamPath: string, method: "GET" | "POST", maximumBytes = 4 * 1024) {
  let body: string | undefined;
  if (method === "POST") {
    body = await request.text();
    if (new TextEncoder().encode(body).byteLength > maximumBytes) return eventPassProxyError("payload_too_large", "La demande est trop volumineuse.", 413);
  }
  const outgoing = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  for (const name of ["cookie", "x-csrf-token", "idempotency-key"]) {
    const value = request.headers.get(name);
    if (value) outgoing.set(name, value);
  }
  if (method === "POST") outgoing.set("Content-Type", "application/json");
  try {
    const upstream = await fetch(`${apiBaseURL}${upstreamPath}`, { method, body, headers: outgoing, cache: "no-store", signal: AbortSignal.timeout(12_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return eventPassProxyError("service_unavailable", "La billetterie est temporairement indisponible.", 503, { "Retry-After": "5" });
  }
}

export function eventPassProxyError(code: string, message: string, status: number, headers: Record<string, string> = {}) {
  return Response.json({ success: false, error: { code, message } }, { status, headers: { "Cache-Control": "no-store", ...headers } });
}
