import type { NextRequest } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function GET(request: NextRequest) {
  const parameters = new URLSearchParams();
  for (const key of ["q", "search", "type", "locale", "per_type"]) {
    const value = request.nextUrl.searchParams.get(key);
    if (value) parameters.set(key, value.slice(0, 200));
  }
  if (!parameters.has("locale")) parameters.set("locale", "fr");
  const requestHeaders = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  const cookie = request.headers.get("cookie");
  if (cookie) requestHeaders.set("Cookie", cookie);
  try {
    const upstream = await fetch(`${apiBaseURL}/api/v3/search?${parameters}`, {
      headers: requestHeaders,
      cache: "no-store",
      signal: AbortSignal.timeout(10_000),
    });
    return new Response(await upstream.arrayBuffer(), {
      status: upstream.status,
      headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" },
    });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "La recherche globale est temporairement indisponible." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}

