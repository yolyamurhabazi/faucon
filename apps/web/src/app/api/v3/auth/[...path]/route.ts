import type { NextRequest } from "next/server";

const allowedRoutes = new Set([
  "login",
  "register",
  "me",
  "logout",
  "logout-all",
  "email/request",
  "email/verify",
  "password/forgot",
  "password/reset",
  "sessions",
  "mfa",
  "mfa/totp/enroll",
  "mfa/totp/confirm",
  "mfa/totp/disable",
  "mfa/login",
]);

const apiBaseUrl = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const publicWebUrl = (process.env.LMS_PUBLIC_WEB_URL ?? "http://localhost:3000").replace(/\/$/, "");
const safeUUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

interface AuthRouteContext {
  params: Promise<{ path: string[] }>;
}

export async function GET(request: NextRequest, context: AuthRouteContext) {
  return proxyAuthRequest(request, context, "GET");
}

export async function POST(request: NextRequest, context: AuthRouteContext) {
  return proxyAuthRequest(request, context, "POST");
}

export async function DELETE(request: NextRequest, context: AuthRouteContext) {
  return proxyAuthRequest(request, context, "DELETE");
}

async function proxyAuthRequest(request: NextRequest, context: AuthRouteContext, method: "GET" | "POST" | "DELETE") {
  const { path } = await context.params;
  const route = path.join("/");
  const validGet = method === "GET" && (route === "me" || route === "sessions" || route === "mfa");
  const validPost = method === "POST" && allowedRoutes.has(route) && route !== "me" && route !== "sessions";
  const validDelete = method === "DELETE" && path.length === 2 && path[0] === "sessions" && safeUUID.test(path[1]);
  if (!validGet && !validPost && !validDelete) {
    return Response.json(
      { success: false, error: { code: "not_found", message: "Authentication route not found." }, meta: { api_version: "v3" } },
      { status: 404, headers: { "Cache-Control": "no-store" } },
    );
  }

  const contentLength = Number(request.headers.get("content-length") ?? "0");
  if (Number.isFinite(contentLength) && contentLength > 65_536) {
    return Response.json(
      { success: false, error: { code: "payload_too_large", message: "The request is too large." }, meta: { api_version: "v3" } },
      { status: 413, headers: { "Cache-Control": "no-store" } },
    );
  }

  const body = method === "POST" ? await request.text() : undefined;
  if (body && new TextEncoder().encode(body).byteLength > 65_536) {
    return Response.json(
      { success: false, error: { code: "payload_too_large", message: "The request is too large." }, meta: { api_version: "v3" } },
      { status: 413, headers: { "Cache-Control": "no-store" } },
    );
  }

  const upstreamHeaders = new Headers({ Accept: "application/json", Origin: publicWebUrl });
  if (method === "POST") upstreamHeaders.set("Content-Type", "application/json");
  const cookie = request.headers.get("cookie");
  const csrf = request.headers.get("x-csrf-token");
  if (cookie) upstreamHeaders.set("Cookie", cookie);
  if (csrf) upstreamHeaders.set("X-CSRF-Token", csrf);

  try {
    const upstream = await fetch(`${apiBaseUrl}/api/v3/auth/${route}`, {
      method,
      body,
      headers: upstreamHeaders,
      cache: "no-store",
      signal: AbortSignal.timeout(15_000),
    });
    const responseHeaders = new Headers({
      "Cache-Control": upstream.headers.get("cache-control") ?? "no-store",
      "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8",
    });
    const retryAfter = upstream.headers.get("retry-after");
    if (retryAfter) responseHeaders.set("Retry-After", retryAfter);
    const cookieHeaders = (upstream.headers as Headers & { getSetCookie?: () => string[] }).getSetCookie?.()
      ?? (upstream.headers.get("set-cookie") ? [upstream.headers.get("set-cookie") as string] : []);
    for (const setCookie of cookieHeaders) responseHeaders.append("Set-Cookie", setCookie);
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: responseHeaders });
  } catch {
    return Response.json(
      { success: false, error: { code: "service_unavailable", message: "Authentication is temporarily unavailable." }, meta: { api_version: "v3" } },
      { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } },
    );
  }
}
