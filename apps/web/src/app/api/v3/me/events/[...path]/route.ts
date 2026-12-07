import type { NextRequest } from "next/server";
import { proxyEventManagement } from "@/lib/event-management-proxy";
interface Context { params: Promise<{ path: string[] }> }
export async function GET(request: NextRequest, context: Context) { return proxyEventManagement(request, "GET", (await context.params).path); }
export async function POST(request: NextRequest, context: Context) { return proxyEventManagement(request, "POST", (await context.params).path); }
export async function PATCH(request: NextRequest, context: Context) { return proxyEventManagement(request, "PATCH", (await context.params).path); }
