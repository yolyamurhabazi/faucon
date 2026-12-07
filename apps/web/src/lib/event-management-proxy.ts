import type { NextRequest } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const identifierPattern = /^[\p{L}\p{N}]+(?:-[\p{L}\p{N}]+)*$|^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/iu;
type Method = "GET" | "POST" | "PATCH";

export async function proxyEventManagement(request: NextRequest, method: Method, path: string[] = [], admin = false) {
  let upstreamPath = admin ? "/api/v3/admin/events" : "/api/v3/me/events";
  if (admin) {
    if (method === "GET" && path.length === 1 && path[0] === "moderation") upstreamPath += "/moderation";
    else if (method === "POST" && path.length === 2 && identifierPattern.test(path[0]) && path[1] === "moderate") upstreamPath += `/${encodeURIComponent(path[0])}/moderate`;
    else return notFound();
  } else if (path.length === 0 && (method === "GET" || method === "POST")) {
    // Collection.
  } else if (method === "GET" && path.length === 1 && path[0] === "options") upstreamPath += "/options";
  else if ((method === "GET" || method === "PATCH") && path.length === 2 && identifierPattern.test(path[0]) && path[1] === "editor") upstreamPath += `/${encodeURIComponent(path[0])}/editor`;
  else if (method === "POST" && path.length === 2 && identifierPattern.test(path[0]) && path[1] === "submit") upstreamPath += `/${encodeURIComponent(path[0])}/submit`;
  else return notFound();

  if (method === "GET") {
    const source = request.nextUrl.searchParams, status = source.get("status") ?? "", search = (source.get("search") ?? "").trim(), page = source.get("page") ?? "1";
    const statuses = admin ? new Set(["", "pending", "published", "rejected"]) : new Set(["", "draft", "pending", "published", "rejected", "unpublished", "canceled"]);
    if (!statuses.has(status) || search.length > 255 || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    upstreamPath += `?${new URLSearchParams({ status, search, page, per_page: "12", locale: "fr" })}`;
  } else if (request.nextUrl.searchParams.size) upstreamPath += "?locale=fr";

  const maximumBytes = path.at(-1) === "submit" ? 1024 : 256 * 1024;
  const declaredLength = Number(request.headers.get("content-length") ?? "0");
  if (Number.isFinite(declaredLength) && declaredLength > maximumBytes) return Response.json({ success: false, error: { code: "payload_too_large", message: "La requête est trop volumineuse." } }, { status: 413 });
  const body = method === "GET" ? new ArrayBuffer(0) : await request.arrayBuffer();
  if (body.byteLength > maximumBytes) return Response.json({ success: false, error: { code: "payload_too_large", message: "La requête est trop volumineuse." } }, { status: 413 });
  const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  for (const name of ["cookie", "x-csrf-token", "idempotency-key"]) { const value = request.headers.get(name); if (value) headers.set(name, value); }
  if (method !== "GET") headers.set("Content-Type", "application/json");
  try {
    const upstream = await fetch(`${apiBaseURL}${upstreamPath}`, { method, body: body.byteLength ? body : undefined, headers, cache: "no-store", signal: AbortSignal.timeout(15_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "La gestion des événements est temporairement indisponible." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}
function invalid() { return Response.json({ success: false, error: { code: "validation_failed", message: "La demande événementielle est invalide." } }, { status: 422, headers: { "Cache-Control": "no-store" } }); }
function notFound() { return Response.json({ success: false, error: { code: "not_found", message: "Route événementielle introuvable." } }, { status: 404, headers: { "Cache-Control": "no-store" } }); }
