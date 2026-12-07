import type { NextRequest } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const usernamePattern = /^[\p{L}\p{N}._-]{1,80}$/u;

export async function POST(request: NextRequest, context: { params: Promise<{ username: string }> }) {
  const { username } = await context.params; const idempotency = request.headers.get("idempotency-key") ?? "";
  if (!usernamePattern.test(username) || !/^[0-9a-f-]{36}$/i.test(idempotency)) return Response.json({ success: false, error: { code: "validation_failed", message: "La demande de rendez-vous est invalide." } }, { status: 422 });
  const body = await request.arrayBuffer(); if (body.byteLength > 8_192) return Response.json({ success: false, error: { code: "payload_too_large", message: "La demande est trop volumineuse." } }, { status: 413 });
  const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr", "Content-Type": "application/json", "Idempotency-Key": idempotency });
  for (const name of ["cookie", "x-csrf-token"]) { const value = request.headers.get(name); if (value) headers.set(name, value); }
  try { const upstream = await fetch(`${apiBaseURL}/api/v3/instructors/${encodeURIComponent(username)}/meeting-bookings`, { method: "POST", headers, body, cache: "no-store", signal: AbortSignal.timeout(15_000) }); return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } }); }
  catch { return Response.json({ success: false, error: { code: "service_unavailable", message: "Le service de rendez-vous est temporairement indisponible." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } }); }
}
