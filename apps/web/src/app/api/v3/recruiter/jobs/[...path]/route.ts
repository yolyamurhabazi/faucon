import type { NextRequest } from "next/server";
import { proxyCareer } from "@/lib/career-proxy";

const identifier=/^[A-Za-z0-9][A-Za-z0-9_-]{0,179}$/;
const uuid=/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
interface Context{params:Promise<{path:string[]}>}
export async function GET(request:NextRequest,context:Context){const path=(await context.params).path;if(path.length!==2||!identifier.test(path[0])||path[1]!=="applications")return notFound();const query=new URL(request.url).searchParams;const safe=new URLSearchParams({locale:"fr",per_page:"12"});for(const key of ["status","search","page"]){const value=query.get(key)?.trim();if(value)safe.set(key,value.slice(0,255));}return proxyCareer(request,`/api/v3/recruiter/jobs/${encodeURIComponent(path[0])}/applications?${safe}`,"GET");}
export async function PATCH(request:NextRequest,context:Context){const path=(await context.params).path;if(path.length!==3||!identifier.test(path[0])||path[1]!=="applications"||!uuid.test(path[2]))return notFound();return proxyCareer(request,`/api/v3/recruiter/jobs/${encodeURIComponent(path[0])}/applications/${path[2]}?locale=fr`,"PATCH");}
export async function POST(request:NextRequest,context:Context){const path=(await context.params).path;if(path.length!==4||!identifier.test(path[0])||path[1]!=="applications"||!uuid.test(path[2])||path[3]!=="interviews")return notFound();return proxyCareer(request,`/api/v3/recruiter/jobs/${encodeURIComponent(path[0])}/applications/${path[2]}/interviews?locale=fr`,"POST");}
function notFound(){return Response.json({success:false,error:{code:"not_found",message:"Career route not found."}},{status:404});}
