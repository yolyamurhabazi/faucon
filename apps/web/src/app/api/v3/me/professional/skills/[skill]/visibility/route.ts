import type { NextRequest } from "next/server";
import { proxyProfessionalProfile } from "@/lib/professional-profile-proxy";
const uuid=/^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;
export async function PUT(request:NextRequest,{params}:{params:Promise<{skill:string}>}){const {skill}=await params;if(!uuid.test(skill))return Response.json({success:false,error:{code:"skill_not_found",message:"Compétence introuvable."}},{status:404});return proxyProfessionalProfile(request,`/api/v3/me/professional/skills/${skill}/visibility`,"PUT",4*1024)}
