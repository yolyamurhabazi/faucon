import type { NextRequest } from "next/server";
import { proxyProfessionalProfile } from "@/lib/professional-profile-proxy";
export async function GET(request:NextRequest){return proxyProfessionalProfile(request,"/api/v3/me/professional/profile","GET")}
export async function PUT(request:NextRequest){return proxyProfessionalProfile(request,"/api/v3/me/professional/profile","PUT")}
