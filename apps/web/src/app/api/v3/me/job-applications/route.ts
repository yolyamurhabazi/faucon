import type { NextRequest } from "next/server";
import { proxyCareer } from "@/lib/career-proxy";

export async function GET(request:NextRequest){const query=new URL(request.url).searchParams;const safe=new URLSearchParams({locale:"fr",per_page:"12"});for(const key of ["status","search","page"]){const value=query.get(key)?.trim();if(value)safe.set(key,value.slice(0,255));}return proxyCareer(request,`/api/v3/me/job-applications?${safe}`,"GET");}
