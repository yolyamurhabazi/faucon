import type { NextRequest } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8080").replace(/\/$/, "");

export async function proxyContactAdministration(request: NextRequest, method: "GET" | "POST" | "DELETE", path = "") {
  let body: string | undefined;
  if (method === "POST") {
    body = await request.text();
    if (new TextEncoder().encode(body).byteLength > 16 * 1024) {
      return Response.json({ success: false, error: { code: "payload_too_large", message: "La réponse est trop volumineuse." } }, { status: 413 });
    }
  }
  const outgoing = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  for (const name of ["cookie", "x-csrf-token", "idempotency-key", "x-request-id"]) {
    const value = request.headers.get(name);
    if (value) outgoing.set(name, value);
  }
  if (body !== undefined) outgoing.set("Content-Type", "application/json");
  const query = request.nextUrl.search;
  try {
    const upstream = await fetch(`${apiBaseURL}/api/v3/admin/contact-messages${path ? `/${path}` : ""}${query}`, {
      method, body, headers: outgoing, cache: "no-store", signal: AbortSignal.timeout(15_000),
    });
    return new Response(await upstream.arrayBuffer(), {
      status: upstream.status,
      headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" },
    });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Le service de contact est temporairement indisponible." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}
