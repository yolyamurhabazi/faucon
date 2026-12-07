import type { NextRequest } from "next/server";
import { proxyEvent } from "@/lib/event-proxy";
export async function GET(request: NextRequest) { return proxyEvent(request, "", "GET"); }
