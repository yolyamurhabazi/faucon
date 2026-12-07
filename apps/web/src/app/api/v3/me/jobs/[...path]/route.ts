import type { NextRequest } from "next/server";
import { proxyCareer } from "@/lib/career-proxy";

const identifier=/^[A-Za-z0-9][A-Za-z0-9_-]{0,179}$/;
interface Context{params:Promise<{path:string[]}>}
export async function GET(request:NextRequest,context:Context){const path=(await context.params).path;if(path.length!==2||!identifier.test(path[0])||path[1]!=="application")return Response.json({success:false,error:{code:"not_found",message:"Career route not found."}},{status:404});return proxyCareer(request,`/api/v3/me/jobs/${encodeURIComponent(path[0])}/application?locale=fr`,"GET");}
