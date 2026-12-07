import type { NextRequest } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const uuidPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const statuses = new Set(["processing", "shipped", "delivered"]);
interface RouteContext { params: Promise<{ identifier: string }>; }

export async function PATCH(request: NextRequest, context: RouteContext) {
  const { identifier } = await context.params;
  const key = request.headers.get("idempotency-key") ?? "";
  if (!uuidPattern.test(identifier) || !uuidPattern.test(key)) return invalid("Les identifiants de livraison sont invalides.");
  const declared = Number(request.headers.get("content-length") ?? "0");
  if (Number.isFinite(declared) && declared > 1024) return tooLarge();
  const raw = await request.arrayBuffer();
  if (raw.byteLength > 1024) return tooLarge();
  let input: { status?: unknown };
  try { input = JSON.parse(new TextDecoder().decode(raw)) as { status?: unknown }; }
  catch { return invalid("Le statut de livraison est invalide."); }
  if (typeof input.status !== "string" || !statuses.has(input.status)) return invalid("Le statut de livraison est invalide.");
  const outgoing = new Headers({ Accept: "application/json", "Content-Type": "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr", "Idempotency-Key": key });
  for (const name of ["cookie", "x-csrf-token"]) { const value = request.headers.get(name); if (value) outgoing.set(name, value); }
  try {
    const upstream = await fetch(`${apiBaseURL}/api/v3/me/product-fulfillments/${encodeURIComponent(identifier)}?locale=fr`, { method: "PATCH", body: JSON.stringify({ status: input.status }), headers: outgoing, cache: "no-store", signal: AbortSignal.timeout(10_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "La livraison n’a pas pu être mise à jour." } }, { status: 503, headers: { "Cache-Control": "private, no-store", "Retry-After": "5" } });
  }
}

function invalid(message: string) { return Response.json({ success: false, error: { code: "validation_failed", message } }, { status: 422, headers: { "Cache-Control": "private, no-store" } }); }
function tooLarge() { return Response.json({ success: false, error: { code: "payload_too_large", message: "La requête est trop volumineuse." } }, { status: 413, headers: { "Cache-Control": "private, no-store" } }); }
