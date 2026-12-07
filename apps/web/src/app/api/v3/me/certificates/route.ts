import type { NextRequest } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function GET(request: NextRequest) {
  const query = new URLSearchParams();
  const kind = request.nextUrl.searchParams.get("kind") ?? "";
  const status = request.nextUrl.searchParams.get("status") ?? "";
  const search = (request.nextUrl.searchParams.get("search") ?? "").slice(0, 255);
  const page = request.nextUrl.searchParams.get("page") ?? "1";
  if (["", "course", "quiz", "bundle"].includes(kind)) query.set("kind", kind);
  if (["", "active", "revoked"].includes(status)) query.set("status", status);
  if (search) query.set("search", search);
  if (/^[1-9][0-9]{0,5}$/.test(page)) query.set("page", page);
  query.set("per_page", "12");

  const headers = new Headers({ Accept: "application/json" });
  const cookie = request.headers.get("cookie");
  if (cookie) headers.set("Cookie", cookie);
  try {
    const upstream = await fetch(`${apiBaseURL}/api/v3/me/certificates?${query}`, { headers, cache: "no-store", signal: AbortSignal.timeout(10_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Certificates are temporarily unavailable." }, meta: { api_version: "v3" } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}
