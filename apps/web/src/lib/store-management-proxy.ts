import type { NextRequest } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const identifierPattern = /^[\p{L}\p{N}]+(?:-[\p{L}\p{N}]+)*$|^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/iu;

export async function proxyStoreManagement(request: NextRequest, method: "GET" | "POST" | "PUT" | "PATCH" | "DELETE", path: string[] = []) {
  let upstreamPath = "/api/v3/me/products";
  if (path.length === 1 && identifierPattern.test(path[0])) upstreamPath += `/${encodeURIComponent(path[0])}`;
  else if (path.length === 2 && identifierPattern.test(path[0]) && path[1] === "submit") upstreamPath += `/${encodeURIComponent(path[0])}/submit`;
  else if (path.length === 2 && identifierPattern.test(path[0]) && path[1] === "files") upstreamPath += `/${encodeURIComponent(path[0])}/files`;
  else if (path.length === 3 && identifierPattern.test(path[0]) && path[1] === "files" && identifierPattern.test(path[2])) upstreamPath += `/${encodeURIComponent(path[0])}/files/${encodeURIComponent(path[2])}`;
  else if (path.length) return notFound();

  if (method === "GET" && path.length === 0) {
    const source = request.nextUrl.searchParams;
    const status = source.get("status") ?? "", search = (source.get("search") ?? "").trim(), page = source.get("page") ?? "1";
    if (!new Set(["", "draft", "pending", "active", "inactive"]).has(status) || search.length > 200 || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    upstreamPath += `?${new URLSearchParams({ status, search, page, per_page: "12", locale: "fr" })}`;
  }
  const contentType = request.headers.get("content-type") ?? "";
  const multipart = contentType.toLowerCase().startsWith("multipart/form-data;");
  const maximumBytes = multipart ? 101 * 1024 * 1024 : path.at(-1) === "submit" ? 1024 : 96 * 1024;
  const declaredLength = Number(request.headers.get("content-length") ?? "0");
  if (Number.isFinite(declaredLength) && declaredLength > maximumBytes) return Response.json({ success: false, error: { code: "payload_too_large", message: "La requête est trop volumineuse." } }, { status: 413 });
  const rawBody = method === "GET" || multipart ? new ArrayBuffer(0) : await request.arrayBuffer();
  if (rawBody.byteLength > maximumBytes) return Response.json({ success: false, error: { code: "payload_too_large", message: "La requête est trop volumineuse." } }, { status: 413 });
  const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  for (const name of ["cookie", "x-csrf-token", "idempotency-key"]) { const value = request.headers.get(name); if (value) headers.set(name, value); }
  if (method !== "GET") headers.set("Content-Type", multipart ? contentType : "application/json");
  try {
    const options: RequestInit & { duplex?: "half" } = { method, body: multipart ? request.body : rawBody.byteLength ? rawBody : undefined, headers, cache: "no-store", signal: AbortSignal.timeout(multipart ? 120_000 : 15_000) };
    if (multipart) options.duplex = "half";
    const upstream = await fetch(`${apiBaseURL}${upstreamPath}`, options);
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "La gestion des produits est temporairement indisponible." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}

function invalid() { return Response.json({ success: false, error: { code: "validation_failed", message: "La demande produit est invalide." } }, { status: 422, headers: { "Cache-Control": "no-store" } }); }
function notFound() { return Response.json({ success: false, error: { code: "not_found", message: "Route produit introuvable." } }, { status: 404, headers: { "Cache-Control": "no-store" } }); }
