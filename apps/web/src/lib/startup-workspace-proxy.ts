import type { NextRequest } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const publicID = "[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}";
const allowedPath = new RegExp(`^(?:${publicID}/(?:invitations|invitation-response|milestones|mentorship-sessions)|programs|programs/${publicID}/applications|programs/${publicID}/applications/${publicID}/decision|mentorship-sessions/${publicID}/status)$`, "i");

export async function proxyStartupWorkspace(request: NextRequest, path = "") {
  if (path && !allowedPath.test(path)) return Response.json({ success: false, error: { code: "not_found", message: "Ressource introuvable." } }, { status: 404 });
  const method = request.method === "GET" ? "GET" : "POST";
  let body: ArrayBuffer | undefined;
  if (method === "POST") {
    body = await request.arrayBuffer();
    if (body.byteLength > 32 * 1024) return Response.json({ success: false, error: { code: "payload_too_large", message: "La requête est trop volumineuse." } }, { status: 413 });
  }
  const outgoing = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  for (const name of ["cookie", "x-csrf-token", "idempotency-key"]) { const value = request.headers.get(name); if (value) outgoing.set(name, value); }
  if (method === "POST") outgoing.set("Content-Type", "application/json");
  try {
    const upstream = await fetch(`${apiBaseURL}/api/v3/me/startups${path ? `/${path}` : ""}`, { method, body, headers: outgoing, cache: "no-store", signal: AbortSignal.timeout(15_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "L’espace startups est temporairement indisponible." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}
