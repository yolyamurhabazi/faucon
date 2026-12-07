import { NextRequest, NextResponse } from "next/server";

const apiBaseURL = process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081";
const publicWebOrigin = new URL(process.env.LMS_PUBLIC_WEB_URL ?? "http://127.0.0.1:3000").origin;
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;

export async function GET(request: NextRequest) {
  return proxy(request, "GET");
}

export async function POST(request: NextRequest) {
  const origin = request.headers.get("origin");
  const requestHost = request.headers.get("x-forwarded-host")?.split(",")[0]?.trim() || request.headers.get("host")?.trim();
  let originHost = "";
  try { originHost = origin ? new URL(origin).host : ""; } catch { originHost = ""; }
  if (!requestHost || originHost !== requestHost) return NextResponse.json({ success: false, error: { code: "origin_not_allowed", message: "Origine non autorisée." } }, { status: 403 });
  const length = Number(request.headers.get("content-length") ?? "0");
  if (length > 32_768) return NextResponse.json({ success: false, error: { code: "payload_too_large", message: "Le formulaire est trop volumineux." } }, { status: 413 });
  const key = request.headers.get("idempotency-key")?.trim() ?? "";
  if (!uuid.test(key)) return NextResponse.json({ success: false, error: { code: "validation_failed", message: "Identifiant de requête invalide." } }, { status: 422 });
  return proxy(request, "POST", key);
}

async function proxy(request: NextRequest, method: "GET" | "POST", key = "") {
  try {
    const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr", Origin: publicWebOrigin });
    const cookie = request.headers.get("cookie");
    if (cookie) headers.set("Cookie", cookie);
    let body: string | undefined;
    if (method === "POST") {
      headers.set("Content-Type", "application/json");
      headers.set("Idempotency-Key", key);
      body = await request.text();
    }
    const upstream = await fetch(`${apiBaseURL}/api/v3/contact`, { method, headers, body, cache: "no-store", signal: AbortSignal.timeout(10_000) });
    const responseBody = await upstream.text();
    return new NextResponse(responseBody, { status: upstream.status, headers: { "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8", "Cache-Control": "no-store" } });
  } catch {
    return NextResponse.json({ success: false, error: { code: "service_unavailable", message: "Le service de contact est temporairement indisponible." } }, { status: 503 });
  }
}
