import { NextRequest, NextResponse } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://127.0.0.1:8081").replace(/\/$/, "");
const failClosed = process.env.LMS_IP_ACCESS_GATE_FAIL_CLOSED === "true" || (process.env.LMS_IP_ACCESS_GATE_FAIL_CLOSED === undefined && process.env.NODE_ENV === "production");

export async function proxy(request: NextRequest) {
  const legacyRewrite = legacyMessagingMutationRewrite(request);
  if (process.env.LMS_IP_ACCESS_GATE === "false") return legacyRewrite ?? NextResponse.next();
  if (request.nextUrl.pathname === "/panel/admin/ip-restrictions" || request.nextUrl.pathname.startsWith("/api/v3/admin/ip-restrictions")) return NextResponse.next();

  const headers = new Headers({ Accept: "application/json" });
  if (process.env.LMS_FORWARD_CLIENT_IP === "true") {
    const forwardedFor = request.headers.get("x-forwarded-for") ?? request.headers.get("x-real-ip");
    if (forwardedFor) headers.set("X-Forwarded-For", forwardedFor);
    const countryHeader = process.env.LMS_TRUSTED_COUNTRY_HEADER?.trim();
    if (countryHeader) {
      const country = request.headers.get(countryHeader);
      if (country) headers.set(countryHeader, country);
    }
  }

  try {
    const upstream = await fetch(`${apiBaseURL}/api/v3/access/check`, { headers, cache: "no-store", signal: AbortSignal.timeout(2_500) });
    if (upstream.status === 403) {
      if (request.nextUrl.pathname.startsWith("/api/")) {
        return new NextResponse(await upstream.arrayBuffer(), { status: 403, headers: { "Cache-Control": "no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
      }
      const destination = request.nextUrl.clone();
      destination.pathname = "/access-restricted";
      destination.search = new URLSearchParams({ from: request.nextUrl.pathname }).toString();
      return NextResponse.redirect(destination, 307);
    }
    if (!upstream.ok && failClosed) return unavailable(request);
  } catch {
    if (failClosed) return unavailable(request);
  }
  return legacyRewrite ?? NextResponse.next();
}

function legacyMessagingMutationRewrite(request: NextRequest) {
  if (request.method !== "POST") return null;
  const match = request.nextUrl.pathname.match(/^\/panel\/professional\/messages\/([0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12})$/i);
  if (!match) return null;
  const destination = request.nextUrl.clone();
  destination.pathname = `/api/v3/legacy/panel/professional/messages/${match[1]}`;
  return NextResponse.rewrite(destination);
}

function unavailable(request: NextRequest) {
  if (request.nextUrl.pathname.startsWith("/api/")) return Response.json({ success: false, error: { code: "access_gate_unavailable", message: "Le contrôle d’accès est temporairement indisponible." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  return new NextResponse("Service temporairement indisponible.", { status: 503, headers: { "Cache-Control": "no-store", "Content-Type": "text/plain; charset=utf-8", "Retry-After": "5" } });
}

export const config = {
  matcher: ["/((?!_next/static|_next/image|assets/|favicon.ico|access-restricted).*)"],
};
