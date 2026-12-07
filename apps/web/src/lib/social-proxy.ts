import type { NextRequest } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

const uuid = "[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}";
const allowedPath = new RegExp(
  `^(feed|events|posts(?:/${uuid}(?:/(?:reactions|bookmark|comments|shares))?)?|comments/${uuid}/reactions|media/${uuid}|stories/${uuid}/media)$`,
  "i",
);

export async function proxySocial(request: NextRequest, path: string, method: "GET" | "POST") {
  if (!allowedPath.test(path)) return Response.json({ success: false, error: { code: "route_not_found", message: "Social route not found." } }, { status: 404 });
  let body: ArrayBuffer | undefined;
  if (method === "POST") {
    body = await request.arrayBuffer();
    if (body.byteLength > 64 * 1024) return Response.json({ success: false, error: { code: "payload_too_large", message: "The request is too large." } }, { status: 413 });
  }
  const outgoing = new Headers({ Accept: request.headers.get("accept") ?? "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  for (const name of ["cookie", "x-csrf-token", "idempotency-key", "range"]) {
    const value = request.headers.get(name);
    if (value) outgoing.set(name, value);
  }
  if (method === "POST") outgoing.set("Content-Type", request.headers.get("content-type") ?? "application/json");
  const query = method === "GET" ? request.nextUrl.search : "";
  try {
    const upstream = await fetch(`${apiBaseURL}/api/v3/social/${path}${query}`, { method, body, headers: outgoing, cache: "no-store", signal: AbortSignal.timeout(15_000) });
    const responseHeaders = new Headers();
    for (const name of ["content-type", "content-length", "content-range", "accept-ranges", "last-modified", "cache-control"]) {
      const value = upstream.headers.get(name);
      if (value) responseHeaders.set(name, value);
    }
    responseHeaders.set("X-Content-Type-Options", "nosniff");
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: responseHeaders });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Le réseau professionnel est temporairement indisponible." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}
