import type { NextRequest } from "next/server";

const apiBaseUrl = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const safeUUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
interface Context { params: Promise<{ identifier: string; path: string[] }>; }

export async function GET(request: NextRequest, context: Context) { return dispatch(request, context, "GET"); }
export async function POST(request: NextRequest, context: Context) { return dispatch(request, context, "POST"); }
export async function PATCH(request: NextRequest, context: Context) { return dispatch(request, context, "PATCH"); }
export async function DELETE(request: NextRequest, context: Context) { return dispatch(request, context, "DELETE"); }

async function dispatch(request: NextRequest, context: Context, method: "GET" | "POST" | "PATCH" | "DELETE") {
  const { identifier, path } = await context.params;
  if (!validIdentifier(identifier)) return invalid();
  const upstreamPath = resolvePath(identifier, path, method);
  if (!upstreamPath) return invalid();
  const mutation = method !== "GET";
  const key = request.headers.get("idempotency-key") ?? "";
  if (mutation && !safeUUID.test(key)) return invalid();
  const contentType = request.headers.get("content-type") ?? "";
  const multipart = contentType.toLowerCase().startsWith("multipart/form-data;");
  const maximumBytes = multipart ? 26 * 1024 * 1024 : 128 * 1024;
  const declaredLength = Number(request.headers.get("content-length") ?? "0");
  if (Number.isFinite(declaredLength) && declaredLength > maximumBytes) return tooLarge();
  const body = !multipart && (method === "POST" || method === "PATCH") ? await request.text() : "";
  if (body && new TextEncoder().encode(body).byteLength > maximumBytes) return tooLarge();
  const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  for (const name of ["cookie", "x-csrf-token"]) { const value = request.headers.get(name); if (value) headers.set(name, value); }
  if (mutation) headers.set("Idempotency-Key", key);
  if (multipart) headers.set("Content-Type", contentType);
  else if (body) headers.set("Content-Type", "application/json");
  try {
    const options: RequestInit & { duplex?: "half" } = { method, body: multipart ? request.body : body || undefined, headers, cache: "no-store", signal: AbortSignal.timeout(multipart ? 120_000 : 15_000) };
    if (multipart) options.duplex = "half";
    const upstream = await fetch(`${apiBaseUrl}${upstreamPath}${upstreamPath.includes("?") ? "&" : "?"}locale=fr`, options);
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Course curriculum is temporarily unavailable." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}

function resolvePath(identifier: string, path: string[], method: string) {
  const root = `/api/v3/instructor/courses/${encodeURIComponent(identifier)}`;
  if (method === "GET" && path.length === 1 && path[0] === "curriculum") return `${root}/curriculum`;
  if (method === "POST" && path.length === 1 && path[0] === "chapters") return `${root}/chapters`;
  if ((method === "PATCH" || method === "DELETE") && path.length === 2 && path[0] === "chapters" && safeUUID.test(path[1])) return `${root}/chapters/${path[1]}`;
  if (method === "POST" && path.length === 3 && path[0] === "chapters" && safeUUID.test(path[1]) && path[2] === "text-lessons") return `${root}/chapters/${path[1]}/text-lessons`;
  if ((method === "PATCH" || method === "DELETE") && path.length === 3 && path[0] === "items" && safeUUID.test(path[1]) && path[2] === "text-lesson") return `${root}/items/${path[1]}/text-lesson`;
  if (method === "POST" && path.length === 3 && path[0] === "chapters" && safeUUID.test(path[1]) && ["files", "sessions", "quizzes", "assignments"].includes(path[2])) return `${root}/chapters/${path[1]}/${path[2]}`;
  if (method === "POST" && path.length === 3 && path[0] === "chapters" && safeUUID.test(path[1]) && path[2] === "file-uploads") return `${root}/chapters/${path[1]}/file-uploads`;
  if ((method === "PATCH" || method === "DELETE") && path.length === 3 && path[0] === "items" && safeUUID.test(path[1]) && ["file", "session", "quiz", "assignment"].includes(path[2])) return `${root}/items/${path[1]}/${path[2]}`;
  if (method === "PATCH" && path.length === 3 && path[0] === "items" && safeUUID.test(path[1]) && path[2] === "uploaded-file") return `${root}/items/${path[1]}/uploaded-file`;
  if (method === "POST" && path.length === 3 && path[0] === "items" && safeUUID.test(path[1]) && path[2] === "questions") return `${root}/items/${path[1]}/questions`;
  if ((method === "PATCH" || method === "DELETE") && path.length === 4 && path[0] === "items" && safeUUID.test(path[1]) && path[2] === "questions" && safeUUID.test(path[3])) return `${root}/items/${path[1]}/questions/${path[3]}`;
  if (method === "POST" && path.length === 4 && path[0] === "items" && safeUUID.test(path[1]) && path[2] === "questions" && path[3] === "reorder") return `${root}/items/${path[1]}/questions/reorder`;
  if (method === "POST" && path.length === 3 && path[0] === "items" && safeUUID.test(path[1]) && path[2] === "assignment-resources") return `${root}/items/${path[1]}/assignment-resources`;
  if ((method === "PATCH" || method === "DELETE") && path.length === 4 && path[0] === "items" && safeUUID.test(path[1]) && path[2] === "assignment-resources" && safeUUID.test(path[3])) return `${root}/items/${path[1]}/assignment-resources/${path[3]}`;
  if (method === "POST" && path.length === 5 && path[0] === "items" && safeUUID.test(path[1]) && path[2] === "assignment-resources" && safeUUID.test(path[3]) && path[4] === "move") return `${root}/items/${path[1]}/assignment-resources/${path[3]}/move`;
  if (method === "POST" && path.length === 2 && path[0] === "curriculum" && path[1] === "reorder") return `${root}/curriculum/reorder`;
  return "";
}

function validIdentifier(value: string) { return Boolean(value && value.length <= 180 && !/[\\/\r\n\0]/.test(value)); }
function invalid() { return Response.json({ success: false, error: { code: "validation_failed", message: "The curriculum request is invalid." } }, { status: 422, headers: { "Cache-Control": "no-store" } }); }
function tooLarge() { return Response.json({ success: false, error: { code: "payload_too_large", message: "The request is too large." } }, { status: 413, headers: { "Cache-Control": "no-store" } }); }
