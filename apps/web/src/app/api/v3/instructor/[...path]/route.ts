import type { NextRequest } from "next/server";

const apiBaseUrl = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const safeUUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
interface RouteContext { params: Promise<{ path: string[] }>; }

export async function GET(request: NextRequest, context: RouteContext) {
  const path = (await context.params).path;
  if (path.length === 2 && path[0] === "assignments" && path[1] === "reviews") {
    const query = allowedQuery(request.nextUrl.searchParams, "assignment");
    return proxy(request, "GET", `/api/v3/instructor/assignments/reviews?${query}`);
  }
	if (path.length === 2 && path[0] === "quizzes" && path[1] === "reviews") {
		const query = allowedQuery(request.nextUrl.searchParams, "quiz");
		return proxy(request, "GET", `/api/v3/instructor/quizzes/reviews?${query}`);
	}
  if (path.length === 4 && path[0] === "assignments" && safeUUID.test(path[1]) && path[2] === "attempts" && safeUUID.test(path[3])) {
    return proxy(request, "GET", `/api/v3/instructor/assignments/${path[1]}/attempts/${path[3]}?locale=fr`);
  }
	if (path.length === 4 && path[0] === "quizzes" && safeUUID.test(path[1]) && path[2] === "attempts" && safeUUID.test(path[3])) {
		return proxy(request, "GET", `/api/v3/instructor/quizzes/${path[1]}/attempts/${path[3]}?locale=fr`);
	}
  return notFound();
}

export async function POST(request: NextRequest, context: RouteContext) {
  const path = (await context.params).path;
  if (path.length === 5 && path[0] === "assignments" && safeUUID.test(path[1]) && path[2] === "attempts" && safeUUID.test(path[3]) && path[4] === "grade") {
    return proxy(request, "POST", `/api/v3/instructor/assignments/${path[1]}/attempts/${path[3]}/grade?locale=fr`, 24 * 1024);
  }
	if (path.length === 7 && path[0] === "quizzes" && safeUUID.test(path[1]) && path[2] === "attempts" && safeUUID.test(path[3]) && path[4] === "questions" && safeUUID.test(path[5]) && path[6] === "grade") {
		return proxy(request, "POST", `/api/v3/instructor/quizzes/${path[1]}/attempts/${path[3]}/questions/${path[5]}/grade?locale=fr`, 24 * 1024);
	}
  return notFound();
}

function allowedQuery(input: URLSearchParams, kind: "assignment" | "quiz") {
  const output = new URLSearchParams({ locale: "fr" });
  const status = input.get("status") ?? "";
	const allowedStatuses = kind === "quiz" ? ["", "waiting", "passed", "failed"] : ["", "not_submitted", "pending", "passed", "not_passed"];
	if (allowedStatuses.includes(status)) output.set("status", status);
  const search = (input.get("search") ?? "").slice(0, 255);
  if (search) output.set("search", search);
  const page = input.get("page") ?? "1";
  if (/^[1-9][0-9]{0,5}$/.test(page)) output.set("page", page);
  output.set("per_page", "12");
  return output.toString();
}

async function proxy(request: NextRequest, method: "GET" | "POST", upstreamPath: string, maximumBytes = 8_192) {
  const length = Number(request.headers.get("content-length") ?? "0");
  if (Number.isFinite(length) && length > maximumBytes) return Response.json({ success: false, error: { code: "payload_too_large", message: "The request is too large." } }, { status: 413 });
  const rawBody = method === "POST" ? await request.text() : "";
  if (rawBody && new TextEncoder().encode(rawBody).byteLength > maximumBytes) return Response.json({ success: false, error: { code: "payload_too_large", message: "The request is too large." } }, { status: 413 });
  const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  const cookie = request.headers.get("cookie");
  const csrf = request.headers.get("x-csrf-token");
  const key = request.headers.get("idempotency-key");
  if (cookie) headers.set("Cookie", cookie);
  if (csrf) headers.set("X-CSRF-Token", csrf);
  if (key && safeUUID.test(key)) headers.set("Idempotency-Key", key);
  if (rawBody) headers.set("Content-Type", "application/json");
  try {
    const upstream = await fetch(`${apiBaseUrl}${upstreamPath}`, { method, body: rawBody || undefined, headers, cache: "no-store", signal: AbortSignal.timeout(15_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Learning is temporarily unavailable." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}

function notFound() { return Response.json({ success: false, error: { code: "not_found", message: "Instructor route not found." } }, { status: 404, headers: { "Cache-Control": "no-store" } }); }
