import type { NextRequest } from "next/server";
import { proxyCareer } from "@/lib/career-proxy";

const uuid=/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
interface Context{params:Promise<{path:string[]}>}
export async function POST(request:NextRequest,context:Context){const path=(await context.params).path;if(path.length!==2||!uuid.test(path[0])||path[1]!=="withdraw")return Response.json({success:false,error:{code:"not_found",message:"Career route not found."}},{status:404});return proxyCareer(request,`/api/v3/me/job-applications/${path[0]}/withdraw?locale=fr`,"POST",4096);}
