import type { NextRequest } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const identifierPattern = /^[\p{L}\p{N}]+(?:-[\p{L}\p{N}]+)*$|^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/iu;

interface RouteContext { params: Promise<{ path: string[] }>; }

export async function GET(request: NextRequest, context: RouteContext) {
  const path = (await context.params).path;
  let upstreamPath = "";
  if (path.length === 1 && path[0] === "categories") upstreamPath = "/api/v3/products/categories";
  else if (path.length === 1 && identifierPattern.test(path[0])) upstreamPath = `/api/v3/products/${encodeURIComponent(path[0])}`;
  else if (path.length === 4 && identifierPattern.test(path[0]) && path[1] === "files" && identifierPattern.test(path[2]) && path[3] === "download") upstreamPath = `/api/v3/products/${encodeURIComponent(path[0])}/files/${encodeURIComponent(path[2])}/download`;
  else return Response.json({ success: false, error: { code: "not_found", message: "Route produit introuvable." } }, { status: 404 });

  const query = request.nextUrl.search;
  const headers = new Headers({ Accept: request.headers.get("accept") ?? "*/*", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  const cookie = request.headers.get("cookie");
  if (cookie) headers.set("Cookie", cookie);
  const range = request.headers.get("range");
  if (range) headers.set("Range", range);
  try {
    const upstream = await fetch(`${apiBaseURL}${upstreamPath}${query}`, { headers, cache: "no-store", signal: AbortSignal.timeout(30_000) });
    const responseHeaders = new Headers({ "Cache-Control": upstream.headers.get("cache-control") ?? "private, no-store" });
    for (const name of ["content-type", "content-disposition", "content-length", "content-range", "accept-ranges", "x-content-type-options"]) {
      const value = upstream.headers.get(name);
      if (value) responseHeaders.set(name, value);
    }
    return new Response(upstream.body, { status: upstream.status, headers: responseHeaders });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Le fichier produit est temporairement indisponible." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}
