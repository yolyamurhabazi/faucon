import type {NextRequest} from "next/server";import {proxyResearchManagement} from "@/lib/research-management-proxy";
export async function GET(request:NextRequest){return proxyResearchManagement(request,"GET")}export async function POST(request:NextRequest){return proxyResearchManagement(request,"POST")}
