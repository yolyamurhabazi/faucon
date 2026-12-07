import type { NextRequest } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const statuses = new Set(["", "pending", "processing", "shipped", "delivered"]);

export async function GET(request: NextRequest) {
  const status = request.nextUrl.searchParams.get("status") ?? "";
  const page = request.nextUrl.searchParams.get("page") ?? "1";
  if (!statuses.has(status) || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid("Les filtres de livraison sont invalides.");
  const outgoing = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  const cookie = request.headers.get("cookie");
  if (cookie) outgoing.set("cookie", cookie);
  const query = new URLSearchParams({ status, page, locale: "fr" });
  try {
    const upstream = await fetch(`${apiBaseURL}/api/v3/me/product-fulfillments?${query}`, { headers: outgoing, cache: "no-store", signal: AbortSignal.timeout(10_000) });
    return privateResponse(upstream);
  } catch {
    return unavailable();
  }
}

async function privateResponse(upstream: Response) { return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } }); }
function invalid(message: string) { return Response.json({ success: false, error: { code: "validation_failed", message } }, { status: 422, headers: { "Cache-Control": "private, no-store" } }); }
function unavailable() { return Response.json({ success: false, error: { code: "service_unavailable", message: "Les livraisons sont temporairement indisponibles." } }, { status: 503, headers: { "Cache-Control": "private, no-store", "Retry-After": "5" } }); }
