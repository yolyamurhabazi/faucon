import type { NextRequest } from "next/server";
import { proxyEventManagement } from "@/lib/event-management-proxy";
export async function GET(request: NextRequest) { return proxyEventManagement(request, "GET"); }
export async function POST(request: NextRequest) { return proxyEventManagement(request, "POST"); }
