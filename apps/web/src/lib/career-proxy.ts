import type { NextRequest } from "next/server";

const apiBaseURL=(process.env.LMS_API_INTERNAL_URL??"http://localhost:8081").replace(/\/$/,"");

export async function proxyCareer(request:NextRequest,upstreamPath:string,method:"GET"|"POST"|"PATCH",maximumBytes=24*1024){
  let body: string|undefined;
  if(method!=="GET"){
    body=await request.text();
    if(new TextEncoder().encode(body).byteLength>maximumBytes)return Response.json({success:false,error:{code:"payload_too_large",message:"The request is too large."}},{status:413});
  }
  const headers=new Headers({Accept:"application/json","Accept-Language":request.headers.get("accept-language")??"fr"});
  const cookie=request.headers.get("cookie"),csrf=request.headers.get("x-csrf-token"),key=request.headers.get("idempotency-key");
  if(cookie)headers.set("Cookie",cookie);
  if(csrf)headers.set("X-CSRF-Token",csrf);
  if(key)headers.set("Idempotency-Key",key);
  if(method!=="GET")headers.set("Content-Type","application/json");
  try{
    const upstream=await fetch(`${apiBaseURL}${upstreamPath}`,{method,body:body||undefined,headers,cache:"no-store",signal:AbortSignal.timeout(15_000)});
    return new Response(await upstream.arrayBuffer(),{status:upstream.status,headers:{"Cache-Control":"private, no-store","Content-Type":upstream.headers.get("content-type")??"application/json; charset=utf-8"}});
  }catch{
    return Response.json({success:false,error:{code:"service_unavailable",message:"Career services are temporarily unavailable."}},{status:503,headers:{"Cache-Control":"no-store","Retry-After":"5"}});
  }
}
