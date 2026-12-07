import type { NextRequest } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function proxyNotifications(
  request: NextRequest,
  upstreamPath: string,
  method: "GET" | "POST",
  csrfOverride?: string,
) {
  const outgoing = new Headers({
    Accept: "application/json",
    "Accept-Language": request.headers.get("accept-language") ?? "fr",
  });
  const cookie = request.headers.get("cookie");
  const csrf = csrfOverride ?? request.headers.get("x-csrf-token");
  if (cookie) outgoing.set("Cookie", cookie);
  if (csrf) outgoing.set("X-CSRF-Token", csrf);
  if (method === "POST") outgoing.set("Content-Type", "application/json");

  try {
    const upstream = await fetch(`${apiBaseURL}${upstreamPath}`, {
      method,
      body: method === "POST" ? "{}" : undefined,
      headers: outgoing,
      cache: "no-store",
      signal: AbortSignal.timeout(10_000),
    });
    return new Response(await upstream.arrayBuffer(), {
      status: upstream.status,
      headers: {
        "Cache-Control": "private, no-store",
        "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8",
      },
    });
  } catch {
    return Response.json(
      { success: false, error: { code: "service_unavailable", message: "Le service de notifications est temporairement indisponible." } },
      { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } },
    );
  }
}

export function safeNotificationQuery(request: NextRequest) {
  const status = request.nextUrl.searchParams.get("status")?.trim().toLowerCase();
  const page = request.nextUrl.searchParams.get("page")?.trim();
  const perPage = request.nextUrl.searchParams.get("per_page")?.trim();
  const query = new URLSearchParams();
  if (status && ["all", "unread", "read"].includes(status)) query.set("status", status);
  if (page && /^\d{1,6}$/.test(page)) query.set("page", page);
  if (perPage && /^\d{1,3}$/.test(perPage)) query.set("per_page", perPage);
  const encoded = query.toString();
  return encoded ? `?${encoded}` : "";
}

export function notificationProxyError(status = 404) {
  return Response.json(
    { success: false, error: { code: "route_not_found", message: "Route de notification introuvable." } },
    { status, headers: { "Cache-Control": "no-store" } },
  );
}
