import type { NextRequest } from "next/server";
import { proxyEvent } from "@/lib/event-proxy";
type Context = { params: Promise<{ path: string[] }> };
export async function GET(request: NextRequest, context: Context) { return proxyEvent(request, (await context.params).path.join("/"), "GET"); }
export async function POST(request: NextRequest, context: Context) { return proxyEvent(request, (await context.params).path.join("/"), "POST"); }
