import type { NextRequest } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const safeCourseIdentifier = /^[a-zA-Z0-9-]{1,128}$/;
const safeResourceIdentifier = /^(?:[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}|-?[1-9][0-9]*)$/i;

interface RouteContext { params: Promise<{ slug: string; file_id: string }>; }

export async function GET(request: NextRequest, context: RouteContext) {
  const { slug, file_id: fileID } = await context.params;
  if (!safeCourseIdentifier.test(slug) || !safeResourceIdentifier.test(fileID)) return notFound();

  const headers = new Headers({ Accept: "application/octet-stream" });
  const cookie = request.headers.get("cookie");
  const range = request.headers.get("range");
  if (cookie) headers.set("Cookie", cookie);
  if (range) headers.set("Range", range);

  try {
    const upstream = await fetch(`${apiBaseURL}/api/v3/learning/${encodeURIComponent(slug)}/files/${encodeURIComponent(fileID)}/download`, {
      headers,
      cache: "no-store",
      redirect: "manual",
      signal: AbortSignal.timeout(30_000),
    });
    const responseHeaders = new Headers({
      "Cache-Control": "private, no-store",
      "Referrer-Policy": "no-referrer",
      "X-Content-Type-Options": "nosniff",
    });
    for (const name of ["content-type", "content-length", "content-disposition", "content-range", "accept-ranges", "location", "retry-after"]) {
      const value = upstream.headers.get(name);
      if (value) responseHeaders.set(name, value);
    }
    return new Response(upstream.status >= 300 && upstream.status < 400 ? null : upstream.body, { status: upstream.status, headers: responseHeaders });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Course file delivery is temporarily unavailable." }, meta: { api_version: "v3" } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}

function notFound() {
  return Response.json({ success: false, error: { code: "course_file_not_found", message: "Course file not found." }, meta: { api_version: "v3" } }, { status: 404, headers: { "Cache-Control": "private, no-store", "X-Content-Type-Options": "nosniff" } });
}
