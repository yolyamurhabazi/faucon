import type { NextRequest } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const identifierPattern = /^[\p{L}\p{N}]+(?:-[\p{L}\p{N}]+)*$|^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/iu;
const publicIdentifierPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/iu;
const maximumResearchUploadBytes = 51 * 1024 * 1024;

type Method = "GET" | "POST" | "PATCH" | "DELETE";

export async function proxyResearchManagement(
  request: NextRequest,
  method: Method,
  path: string[] = [],
  admin = false,
) {
  let upstreamPath = admin ? "/api/v3/admin/research" : "/api/v3/me/research";
  let upload = false;
  let reportQueue = false;

  if (admin) {
    if (method === "GET" && path.length === 1 && path[0] === "moderation") {
      upstreamPath += "/moderation";
    } else if (method === "GET" && path.length === 1 && path[0] === "reports") {
      upstreamPath += "/reports";
      reportQueue = true;
    } else if (method === "POST" && path.length === 3 && path[0] === "reports" && publicIdentifierPattern.test(path[1]) && path[2] === "decide") {
      upstreamPath += `/reports/${encodeURIComponent(path[1])}/decide`;
    } else if (method === "POST" && path.length === 2 && identifierPattern.test(path[0]) && path[1] === "moderate") {
      upstreamPath += `/${encodeURIComponent(path[0])}/moderate`;
    } else {
      return notFound();
    }
  } else if (path.length === 0 && (method === "GET" || method === "POST")) {
    // Collection routes.
  } else if (method === "GET" && path.length === 1 && path[0] === "options") {
    upstreamPath += "/options";
  } else if ((method === "GET" || method === "PATCH") && path.length === 2 && identifierPattern.test(path[0]) && path[1] === "editor") {
    upstreamPath += `/${encodeURIComponent(path[0])}/editor`;
  } else if (method === "POST" && path.length === 2 && identifierPattern.test(path[0]) && path[1] === "submit") {
    upstreamPath += `/${encodeURIComponent(path[0])}/submit`;
  } else if (method === "POST" && path.length === 2 && identifierPattern.test(path[0]) && path[1] === "files") {
    upstreamPath += `/${encodeURIComponent(path[0])}/files`;
    upload = true;
  } else if (
    method === "DELETE" && path.length === 3 && identifierPattern.test(path[0]) && path[1] === "files" &&
    publicIdentifierPattern.test(path[2])
  ) {
    upstreamPath += `/${encodeURIComponent(path[0])}/files/${encodeURIComponent(path[2])}`;
  } else {
    return notFound();
  }

  if (method === "GET") {
    const source = request.nextUrl.searchParams;
    const status = source.get("status") ?? "";
    const search = (source.get("search") ?? "").trim();
    const page = source.get("page") ?? "1";
    const statuses = reportQueue
      ? new Set(["", "open", "reviewing", "resolved", "dismissed", "appealed"])
      : admin
      ? new Set(["", "submitted", "published", "changes_requested", "rejected", "withdrawn", "retracted"])
      : new Set(["", "draft", "submitted", "changes_requested", "published", "rejected", "withdrawn", "retracted"]);
    if (!statuses.has(status) || search.length > 255 || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    upstreamPath += `?${new URLSearchParams({ status, search, page, per_page: "12", locale: "fr" })}`;
  }

  const maximumBytes = upload ? maximumResearchUploadBytes : path.at(-1) === "submit" ? 1024 : 256 * 1024;
  const declaredLength = Number(request.headers.get("content-length") ?? "0");
  if (Number.isFinite(declaredLength) && declaredLength > maximumBytes) return tooLarge();

  const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  for (const name of ["cookie", "x-csrf-token", "idempotency-key"]) {
    const value = request.headers.get(name);
    if (value) headers.set(name, value);
  }
  const contentType = request.headers.get("content-type");
  if (method !== "GET" && method !== "DELETE") {
    headers.set("Content-Type", upload && contentType ? contentType : "application/json");
  }

  try {
    let upstream: Response;
    if (upload) {
      upstream = await fetch(`${apiBaseURL}${upstreamPath}`, {
        method,
        body: request.body,
        headers,
        cache: "no-store",
        signal: AbortSignal.timeout(60_000),
        duplex: "half",
      } as RequestInit & { duplex: "half" });
    } else {
      const body = method === "GET" || method === "DELETE" ? new ArrayBuffer(0) : await request.arrayBuffer();
      if (body.byteLength > maximumBytes) return tooLarge();
      upstream = await fetch(`${apiBaseURL}${upstreamPath}`, {
        method,
        body: body.byteLength ? body : undefined,
        headers,
        cache: "no-store",
        signal: AbortSignal.timeout(15_000),
      });
    }
    return new Response(await upstream.arrayBuffer(), {
      status: upstream.status,
      headers: {
        "Cache-Control": "private, no-store",
        "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8",
      },
    });
  } catch {
    return Response.json(
      { success: false, error: { code: "service_unavailable", message: "La gestion des publications est temporairement indisponible." } },
      { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } },
    );
  }
}

function invalid() {
  return Response.json(
    { success: false, error: { code: "validation_failed", message: "La demande éditoriale est invalide." } },
    { status: 422, headers: { "Cache-Control": "no-store" } },
  );
}

function notFound() {
  return Response.json(
    { success: false, error: { code: "not_found", message: "Route éditoriale introuvable." } },
    { status: 404, headers: { "Cache-Control": "no-store" } },
  );
}

function tooLarge() {
  return Response.json(
    { success: false, error: { code: "payload_too_large", message: "La requête est trop volumineuse." } },
    { status: 413, headers: { "Cache-Control": "no-store" } },
  );
}
