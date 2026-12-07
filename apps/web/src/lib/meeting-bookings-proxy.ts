import type { NextRequest } from "next/server";

import type { MeetingBookingView } from "@/lib/meeting-bookings-types";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function proxyMeetingBookings(request: NextRequest, view: MeetingBookingView) {
  const query = safeQuery(request);
  const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  const cookie = request.headers.get("cookie");
  if (cookie) headers.set("Cookie", cookie);
  try {
    const upstream = await fetch(`${apiBaseURL}/api/v3/me/meeting-bookings/${view}${query}`, { headers, cache: "no-store", signal: AbortSignal.timeout(10_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Le service de rendez-vous est temporairement indisponible." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}

export async function proxyMeetingBookingAction(request: NextRequest, view: MeetingBookingView, identifier: string, action: "access" | "finish") {
  if (!/^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i.test(identifier)) {
    return Response.json({ success: false, error: { code: "validation_failed", message: "Identifiant de rendez-vous invalide." } }, { status: 422 });
  }
  const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  for (const name of ["cookie", "content-type", "x-csrf-token", "idempotency-key"]) {
    const value = request.headers.get(name);
    if (value) headers.set(name, value);
  }
  const body = request.method === "GET" || request.method === "HEAD" ? undefined : await request.arrayBuffer();
  try {
    const upstream = await fetch(`${apiBaseURL}/api/v3/me/meeting-bookings/${view}/${encodeURIComponent(identifier)}/${action}`, {
      method: request.method,
      headers,
      body,
      cache: "no-store",
      signal: AbortSignal.timeout(10_000),
    });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Le service de rendez-vous est temporairement indisponible." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}

function safeQuery(request: NextRequest) {
  const source = request.nextUrl.searchParams;
  const query = new URLSearchParams({ per_page: "12" });
  const search = source.get("search")?.trim();
  const status = source.get("status")?.trim().toLowerCase();
  const type = source.get("meeting_type")?.trim().toLowerCase();
  const page = source.get("page")?.trim();
  const from = source.get("from")?.trim();
  const to = source.get("to")?.trim();
  if (search) query.set("search", search.slice(0, 100));
  if (status && ["pending", "open", "finished", "canceled"].includes(status)) query.set("status", status);
  if (type && ["online", "in_person"].includes(type)) query.set("meeting_type", type);
  if (page && /^\d{1,6}$/.test(page)) query.set("page", page);
  if (from && /^\d{4}-\d{2}-\d{2}$/.test(from)) query.set("from", from);
  if (to && /^\d{4}-\d{2}-\d{2}$/.test(to)) query.set("to", to);
  return `?${query}`;
}
