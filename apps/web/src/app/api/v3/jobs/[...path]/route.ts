import type { NextRequest } from "next/server";
import { proxyCareer } from "@/lib/career-proxy";

const identifier=/^[A-Za-z0-9][A-Za-z0-9_-]{0,179}$/;
const uuid=/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
interface Context{params:Promise<{path:string[]}>}
export async function POST(request:NextRequest,context:Context){const path=(await context.params).path;if(path.length!==2||!identifier.test(path[0])||path[1]!=="applications"||!uuid.test(request.headers.get("idempotency-key")??""))return Response.json({success:false,error:{code:"validation_failed",message:"The career request is invalid."}},{status:422});return proxyCareer(request,`/api/v3/jobs/${encodeURIComponent(path[0])}/applications?locale=fr`,"POST");}
