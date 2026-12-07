import type { NextRequest } from "next/server";
import { proxyProfessionalProfile } from "@/lib/professional-profile-proxy";
export async function POST(request:NextRequest){return proxyProfessionalProfile(request,"/api/v3/me/professional/skills","POST",8*1024)}
