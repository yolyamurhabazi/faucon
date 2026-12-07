import type { NextRequest } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function proxyMessaging(
  request: NextRequest,
  upstreamPath: string,
  method: "GET" | "POST" | "PATCH",
  maximumBytes = 16 * 1024,
  bodyOverride?: string,
) {
  let body: string | undefined;
  if (method !== "GET") {
    body = bodyOverride ?? await request.text();
    if (new TextEncoder().encode(body).byteLength > maximumBytes) {
      return Response.json({ success: false, error: { code: "payload_too_large", message: "The request is too large." } }, { status: 413 });
    }
  }

  const outgoing = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  const cookie = request.headers.get("cookie");
  const csrf = request.headers.get("x-csrf-token");
  const idempotencyKey = request.headers.get("idempotency-key");
  if (cookie) outgoing.set("Cookie", cookie);
  if (csrf) outgoing.set("X-CSRF-Token", csrf);
  if (idempotencyKey) outgoing.set("Idempotency-Key", idempotencyKey);
  if (method !== "GET") outgoing.set("Content-Type", "application/json");

  try {
    const upstream = await fetch(`${apiBaseURL}${upstreamPath}`, {
      method,
      body: body || undefined,
      headers: outgoing,
      cache: "no-store",
      signal: AbortSignal.timeout(15_000),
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
      { success: false, error: { code: "service_unavailable", message: "Messaging services are temporarily unavailable." } },
      { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } },
    );
  }
}

export function messagingError(status = 404) {
  return Response.json({ success: false, error: { code: "route_not_found", message: "Messaging route not found." } }, { status });
}

export function safeConversationQuery(request: NextRequest, mode: "workspace" | "recipients" | "conversation" | "search") {
  const source = request.nextUrl.searchParams;
  const output = new URLSearchParams();
  const allowed = mode === "workspace" ? ["active", "cursor", "limit"]
    : mode === "recipients" ? ["search", "limit"]
      : mode === "conversation" ? ["before", "limit"]
        : ["search", "limit"];
  for (const key of allowed) {
    const value = source.get(key)?.trim();
    if (value) output.set(key, value.slice(0, 256));
  }
  const query = output.toString();
  return query ? `?${query}` : "";
}
