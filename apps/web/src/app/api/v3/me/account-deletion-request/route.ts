import type { NextRequest } from "next/server";

const apiBaseUrl = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const safeUUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export async function GET(request: NextRequest) { return proxy(request, "GET"); }
export async function POST(request: NextRequest) { return proxy(request, "POST"); }
export async function DELETE(request: NextRequest) { return proxy(request, "DELETE"); }

async function proxy(request: NextRequest, method: "GET" | "POST" | "DELETE") {
  const length = Number(request.headers.get("content-length") ?? "0");
  if (Number.isFinite(length) && length > 16_384) return Response.json({ success: false, error: { code: "payload_too_large", message: "La requête est trop volumineuse." } }, { status: 413 });
  const body = method === "GET" ? "" : await request.text();
  if (new TextEncoder().encode(body).byteLength > 16_384) return Response.json({ success: false, error: { code: "payload_too_large", message: "La requête est trop volumineuse." } }, { status: 413 });
  const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  const cookie = request.headers.get("cookie"), csrf = request.headers.get("x-csrf-token"), key = request.headers.get("idempotency-key");
  if (cookie) headers.set("Cookie", cookie);
  if (csrf) headers.set("X-CSRF-Token", csrf);
  if (key && safeUUID.test(key)) headers.set("Idempotency-Key", key);
  if (body) headers.set("Content-Type", "application/json");
  try {
    const upstream = await fetch(`${apiBaseUrl}/api/v3/me/account-deletion-request`, { method, body: body || undefined, headers, cache: "no-store", signal: AbortSignal.timeout(15_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "La gestion du compte est temporairement indisponible." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}
