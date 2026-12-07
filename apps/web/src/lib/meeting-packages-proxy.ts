import type { NextRequest } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function proxyMeetingPackages(request: NextRequest, suffix = "") {
  const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  for (const name of ["cookie", "content-type", "x-csrf-token", "idempotency-key"]) {
    const value = request.headers.get(name);
    if (value) headers.set(name, value);
  }
  const body = request.method === "GET" || request.method === "HEAD" ? undefined : await request.arrayBuffer();
  try {
    const upstream = await fetch(`${apiBaseURL}/api/v3/me/meeting-packages${suffix}`, {
      method: request.method, headers, body, cache: "no-store", signal: AbortSignal.timeout(10_000),
    });
    return new Response(await upstream.arrayBuffer(), {
      status: upstream.status,
      headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" },
    });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Le service des forfaits est temporairement indisponible." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}

export async function proxyMeetingPackageSales(request: NextRequest, view: string) {
  if (view !== "sold" && view !== "purchased") return Response.json({ success: false, error: { code: "not_found", message: "Vue inconnue." } }, { status: 404 });
  const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  const cookie = request.headers.get("cookie");
  if (cookie) headers.set("cookie", cookie);
  try {
    const upstream = await fetch(`${apiBaseURL}/api/v3/me/meeting-package-sales/${view}${request.nextUrl.search}`, { headers, cache: "no-store", signal: AbortSignal.timeout(10_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Le service des forfaits est temporairement indisponible." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}

export async function proxyMeetingPackageSession(request: NextRequest, view: string, sale: string, path = "") {
  if (view !== "sold" && view !== "purchased") return Response.json({ success: false, error: { code: "not_found", message: "Vue inconnue." } }, { status: 404 });
  const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  for (const name of ["cookie", "content-type", "x-csrf-token", "idempotency-key"]) {
    const value = request.headers.get(name);
    if (value) headers.set(name, value);
  }
  const body = request.method === "GET" || request.method === "HEAD" ? undefined : await request.arrayBuffer();
  const suffix = path ? `/${path.split("/").map(encodeURIComponent).join("/")}` : "";
  try {
    const upstream = await fetch(`${apiBaseURL}/api/v3/me/meeting-package-sales/${view}/${encodeURIComponent(sale)}/sessions${suffix}`, {
      method: request.method, headers, body, cache: "no-store", signal: AbortSignal.timeout(10_000),
    });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Le service des séances est temporairement indisponible." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}
