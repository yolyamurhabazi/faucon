import type { NextRequest } from "next/server";

const apiBaseUrl = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const safeUUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

interface RouteContext { params: Promise<{ path: string[] }>; }

export async function GET(request: NextRequest, context: RouteContext) {
  const path = (await context.params).path;
  if (path.length !== 3 || !["messages", "resources"].includes(path[0]) || !safeUUID.test(path[1]) || path[2] !== "attachment") return notFound();
  const headers = new Headers({ Accept: "application/octet-stream" });
  const cookie = request.headers.get("cookie");
  const range = request.headers.get("range");
  if (cookie) headers.set("Cookie", cookie);
  if (range) headers.set("Range", range);
  try {
    const upstream = await fetch(`${apiBaseUrl}/api/v3/assignments/${path[0]}/${path[1]}/attachment`, {
      headers,
      cache: "no-store",
      signal: AbortSignal.timeout(30_000),
    });
    const responseHeaders = new Headers({ "Cache-Control": "private, no-store", "X-Content-Type-Options": "nosniff" });
    for (const name of ["content-type", "content-length", "content-disposition", "content-range", "accept-ranges"]) {
      const value = upstream.headers.get(name);
      if (value) responseHeaders.set(name, value);
    }
    return new Response(upstream.body, { status: upstream.status, headers: responseHeaders });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Assignment storage is temporarily unavailable." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}

function notFound() {
  return Response.json({ success: false, error: { code: "not_found", message: "Assignment attachment not found." } }, { status: 404, headers: { "Cache-Control": "no-store" } });
}
