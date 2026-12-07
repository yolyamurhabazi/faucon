import type { NextRequest } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const uuid = "[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}";
const allowedPath = new RegExp(`^(?:${uuid}/(?:reactions|bookmark|comments|reports)|comments/${uuid}/(?:reactions|reports))$`, "i");

export async function proxyResearchInteraction(request: NextRequest, path: string) {
  if (!allowedPath.test(path)) {
    return Response.json({ success: false, error: { code: "route_not_found", message: "Research interaction route not found." } }, { status: 404 });
  }
  const body = await request.arrayBuffer();
  if (body.byteLength > 16 * 1024) {
    return Response.json({ success: false, error: { code: "payload_too_large", message: "La requête est trop volumineuse." } }, { status: 413 });
  }
  const outgoing = new Headers({
    Accept: "application/json",
    "Accept-Language": request.headers.get("accept-language") ?? "fr",
    "Content-Type": request.headers.get("content-type") ?? "application/json",
  });
  for (const name of ["cookie", "x-csrf-token", "idempotency-key"]) {
    const value = request.headers.get(name);
    if (value) outgoing.set(name, value);
  }
  try {
    const upstream = await fetch(`${apiBaseURL}/api/v3/research/${path}`, {
      method: "POST",
      body,
      headers: outgoing,
      cache: "no-store",
      signal: AbortSignal.timeout(15_000),
    });
    return new Response(await upstream.arrayBuffer(), {
      status: upstream.status,
      headers: {
        "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8",
        "Cache-Control": "no-store",
        "X-Content-Type-Options": "nosniff",
      },
    });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "La discussion scientifique est temporairement indisponible." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}
