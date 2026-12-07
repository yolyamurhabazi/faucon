import type { NextRequest } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const safeUUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
interface CertificateRouteContext { params: Promise<{ code: string }> }

export async function GET(_request: NextRequest, context: CertificateRouteContext) {
  const { code } = await context.params;
  if (!safeUUID.test(code)) return Response.json({ success: false, error: { code: "validation_failed", message: "The verification code is invalid." }, meta: { api_version: "v3" } }, { status: 422 });
  try {
    const upstream = await fetch(`${apiBaseURL}/api/v3/certificates/${code}`, { headers: { Accept: "application/json" }, cache: "no-store", signal: AbortSignal.timeout(10_000) });
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: { "Cache-Control": "no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" } });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Certificate verification is temporarily unavailable." }, meta: { api_version: "v3" } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}
