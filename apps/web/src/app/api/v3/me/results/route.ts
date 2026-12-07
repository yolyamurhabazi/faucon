import type { NextRequest } from "next/server";

const apiBaseUrl = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const allowed = {
  kind: new Set(["", "quiz", "assignment"]),
  status: new Set(["", "passed", "failed", "pending", "in_progress", "expired"]),
  sort: new Set(["", "newest", "oldest", "grade_high", "grade_low"]),
};

export async function GET(request: NextRequest) {
  const values = request.nextUrl.searchParams;
  const kind = values.get("kind") ?? "";
  const status = values.get("status") ?? "";
  const sort = values.get("sort") ?? "newest";
  const search = (values.get("search") ?? "").trim();
  const course = (values.get("course") ?? "").trim();
  const page = values.get("page") ?? "1";
  if (!allowed.kind.has(kind) || !allowed.status.has(status) || !allowed.sort.has(sort) || search.length > 255 || course.length > 128 || !/^[1-9][0-9]{0,5}$/.test(page)) {
    return Response.json({ success: false, error: { code: "validation_failed", message: "Invalid result filters." } }, { status: 422, headers: { "Cache-Control": "no-store" } });
  }
  const query = new URLSearchParams({ kind, status, sort, search, course, page, per_page: "12", locale: "fr" });
  const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  const cookie = request.headers.get("cookie");
  if (cookie) headers.set("Cookie", cookie);
  try {
    const upstream = await fetch(`${apiBaseUrl}/api/v3/me/results?${query}`, { headers, cache: "no-store", signal: AbortSignal.timeout(15_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Results are temporarily unavailable." }, meta: { api_version: "v3" } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}
