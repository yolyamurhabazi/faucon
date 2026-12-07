import type { NextRequest } from "next/server";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");

export async function proxyProfessionalProfile(request: NextRequest, path: string, method: "GET" | "POST" | "PUT", maximumBytes = 16 * 1024) {
  let body: ArrayBuffer | undefined;
  if (method !== "GET") { body = await request.arrayBuffer(); if (body.byteLength > maximumBytes) return Response.json({ success: false, error: { code: "payload_too_large", message: "La requête est trop volumineuse." } }, { status: 413 }); }
  const outgoing = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  for (const name of ["cookie", "x-csrf-token", "idempotency-key"]) { const value=request.headers.get(name);if(value)outgoing.set(name,value); }
  if (method !== "GET") outgoing.set("Content-Type", "application/json");
  try {
    const upstream=await fetch(`${apiBaseURL}${path}`,{method,body,headers:outgoing,cache:"no-store",signal:AbortSignal.timeout(12_000)});
    return new Response(await upstream.arrayBuffer(),{status:upstream.status,headers:{"Cache-Control":"private, no-store","Content-Type":upstream.headers.get("content-type")??"application/json; charset=utf-8"}});
  } catch { return Response.json({success:false,error:{code:"service_unavailable",message:"Le portfolio est temporairement indisponible."}},{status:503,headers:{"Cache-Control":"no-store","Retry-After":"5"}}); }
}
