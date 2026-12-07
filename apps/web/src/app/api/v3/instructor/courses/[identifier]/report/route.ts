import type { NextRequest } from "next/server";

const apiBaseUrl = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const statuses = new Set(["", "completed", "in_progress", "not_started"]);
const sorts = new Set(["", "newest", "oldest", "progress_high", "progress_low", "activity_high", "name"]);

export async function GET(request: NextRequest, context: { params: Promise<{ identifier: string }> }) {
  const { identifier } = await context.params;
  const values = request.nextUrl.searchParams;
  const status = values.get("status") ?? "";
  const sort = values.get("sort") ?? "newest";
  const search = (values.get("search") ?? "").trim();
  const page = values.get("page") ?? "1";
  if (!identifier || identifier.length > 128 || !statuses.has(status) || !sorts.has(sort) || search.length > 255 || !/^[1-9][0-9]{0,5}$/.test(page)) {
    return Response.json({ success: false, error: { code: "validation_failed", message: "Invalid course report filters." } }, { status: 422, headers: { "Cache-Control": "no-store" } });
  }
  const query = new URLSearchParams({ status, sort, search, page, per_page: "12", locale: "fr" });
  const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  const cookie = request.headers.get("cookie");
  if (cookie) headers.set("Cookie", cookie);
  try {
    const upstream = await fetch(`${apiBaseUrl}/api/v3/instructor/courses/${encodeURIComponent(identifier)}/report?${query}`, { headers, cache: "no-store", signal: AbortSignal.timeout(15_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Course report is temporarily unavailable." }, meta: { api_version: "v3" } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}
