import type { NextRequest } from "next/server";

const apiBaseUrl = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const statuses = new Set(["", "requested", "completed", "rejected"]);
const safeUUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export async function GET(request: NextRequest) {
  const input = request.nextUrl.searchParams;
  const status = input.get("status") ?? "", currency = (input.get("currency") ?? "").toUpperCase(), page = input.get("page") ?? "1";
  if (!statuses.has(status) || (currency && !/^[A-Z]{3}$/.test(currency)) || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
  return proxy(request, "GET", `/api/v3/me/payouts?${new URLSearchParams({ status, currency, page })}`);
}

export async function POST(request: NextRequest) {
  return proxy(request, "POST", "/api/v3/me/payouts", 8_192);
}

async function proxy(request: NextRequest, method: "GET" | "POST", path: string, maximumBytes = 8_192) {
  const length = Number(request.headers.get("content-length") ?? "0");
  if (Number.isFinite(length) && length > maximumBytes) return Response.json({ success: false, error: { code: "payload_too_large", message: "The request is too large." } }, { status: 413 });
  const body = method === "POST" ? await request.text() : "";
  if (body && new TextEncoder().encode(body).byteLength > maximumBytes) return Response.json({ success: false, error: { code: "payload_too_large", message: "The request is too large." } }, { status: 413 });
  const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  const cookie = request.headers.get("cookie"), csrf = request.headers.get("x-csrf-token"), key = request.headers.get("idempotency-key");
  if (cookie) headers.set("Cookie", cookie);
  if (csrf) headers.set("X-CSRF-Token", csrf);
  if (key && safeUUID.test(key)) headers.set("Idempotency-Key", key);
  if (body) headers.set("Content-Type", "application/json");
  try {
    const upstream = await fetch(`${apiBaseUrl}${path}`, { method, body: body || undefined, headers, cache: "no-store", signal: AbortSignal.timeout(15_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Payout service is temporarily unavailable." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}

function invalid() { return Response.json({ success: false, error: { code: "validation_failed", message: "Invalid payout request." } }, { status: 422, headers: { "Cache-Control": "no-store" } }); }
